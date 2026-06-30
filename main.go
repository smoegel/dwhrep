package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const version = "1.0.0 Go port"

func main() {
	appVersion := buildAppVersion()

	cfgPath := flag.String("config", "", "path to config file (default: config.json, env: DWHREP_CONFIG)")
	serverMode := flag.Bool("server", false, "run in web server mode")
	sn := flag.String("sn", "", "subscriber number (MSISDN)")
	billDay := flag.Int("billday", 0, "billing day of month (1-28)")
	periodIdx := flag.String("period", "", "period indices: 0,1,2... (0=current, 1=prev month)")
	from := flag.String("from", "", "from date (dd.mm.yyyy) – alternative to --billday")
	to := flag.String("to", "", "to date (dd.mm.yyyy) – alternative to --billday")
	epc := flag.Bool("epc", false, "include EPC CDR data")
	output := flag.String("output", "", "output file path (default: stdout)")
	showVersion := flag.Bool("version", false, "show version")
	flag.Parse()

	if *showVersion {
		fmt.Printf("dwhrep-go version %s\n", appVersion)
		os.Exit(0)
	}

	cfg, err := LoadConfig(*cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}

	initLogger(cfg)

	if *serverMode {
		var dbErrMsg string
		db, err := Connect(cfg)
		if err != nil {
			dbErrMsg = humanDBStartupError(err)
			slog.Error("database connection failed, server will run in degraded mode", "err", err)
			fmt.Printf("WARNING: %s\n", dbErrMsg)
		} else {
			defer db.Close()
		}

		srv := NewServer(db, cfg, dbErrMsg, appVersion)
		if err := srv.Run(); err != nil {
			slog.Error("server error", "err", err)
			os.Exit(1)
		}
		return
	}

	if *sn == "" {
		slog.Error("SN is required")
		flag.Usage()
		os.Exit(1)
	}

	if *billDay > 0 && *periodIdx != "" && *from == "" && *to == "" {
		indices := parseIndices(*periodIdx)
		params := ReportParams{
			SN:           *sn,
			RemoteAddr:   "cli",
			PeriodRanges: computePeriodsFromBillDay(*billDay, indices),
			Epc:          *epc,
		}
		runReport(cfg, params, *output)
		return
	}

	if *from != "" && *to != "" {
		params := ReportParams{
			SN:           *sn,
			RemoteAddr:   "cli",
			PeriodRanges: parseDateRange(*from, *to),
			Epc:          *epc,
		}
		runReport(cfg, params, *output)
		return
	}

	slog.Error("provide either --billday+--period or --from+--to")
	flag.Usage()
	os.Exit(1)
}

func buildAppVersion() string {
	buildTime := time.Now()
	exe, err := os.Executable()
	if err == nil {
		if info, statErr := os.Stat(exe); statErr == nil {
			buildTime = info.ModTime()
		}
	}
	return fmt.Sprintf("%s (%s)", version, buildTime.Local().Format("2006-01-02 15:04:05"))
}

func parseIndices(s string) []int {
	parts := strings.Split(s, ",")
	var indices []int
	for _, p := range parts {
		i, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || i < 0 {
			slog.Warn("ignoring invalid period index", "val", p)
			continue
		}
		indices = append(indices, i)
	}
	return indices
}

func runReport(cfg *Config, params ReportParams, output string) {
	db, err := Connect(cfg)
	if err != nil {
		slog.Error("database connection failed", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	if len(params.PeriodRanges) == 0 {
		slog.Error("no valid periods")
		os.Exit(1)
	}

	slog.Info("starting report generation",
		"sn", params.SN,
		"periods", len(params.PeriodRanges),
		"epc", params.Epc,
	)

	timeout := defaultQueryTimeout
	if cfg.Database.QueryTimeout > 0 {
		timeout = time.Duration(cfg.Database.QueryTimeout) * time.Second
	}
	data, err := GenerateReportWithOptions(db, params, timeout, cfg.Logging.LogSQL)
	if err != nil {
		slog.Error("report generation failed", "err", err)
		os.Exit(1)
	}

	if output != "" {
		if err := os.WriteFile(output, data, 0644); err != nil {
			slog.Error("failed to write output file", "path", output, "err", err)
			os.Exit(1)
		}
		slog.Info("report written", "path", output)
	} else {
		os.Stdout.Write(data)
	}
}

func initLogger(cfg *Config) {
	var level slog.Level
	switch strings.ToLower(cfg.Logging.Level) {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{Level: level}

	var handler slog.Handler
	if cfg.Logging.File != "" {
		logPath := filepath.Clean(cfg.Logging.File)
		if dir := filepath.Dir(logPath); dir != "." {
			if err := os.MkdirAll(dir, 0755); err != nil {
				fmt.Fprintf(os.Stderr, "cannot create log dir %s: %v, using stderr\n", dir, err)
				handler = slog.NewTextHandler(os.Stderr, opts)
			}
		}
		if handler == nil {
			f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
			if err != nil {
				fmt.Fprintf(os.Stderr, "cannot open log file %s: %v, using stderr\n", logPath, err)
				handler = slog.NewTextHandler(os.Stderr, opts)
			} else {
				handler = slog.NewTextHandler(f, opts)
			}
		}
	} else {
		handler = slog.NewTextHandler(os.Stderr, opts)
	}

	slog.SetDefault(slog.New(handler))
}

func humanDBStartupError(err error) string {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "ora-28001") ||
		strings.Contains(msg, "ora-28000") ||
		strings.Contains(msg, "ora-01017") ||
		strings.Contains(msg, "expired") ||
		strings.Contains(msg, "invalid username/password") ||
		strings.Contains(msg, "authorization") ||
		strings.Contains(msg, "not authorized") {
		return "Nepodarilo sa pripojiť do DB: neplatné alebo expirované heslo, prípadne chyba autorizácie."
	}

	return "Nepodarilo sa pripojiť do DB. Skontrolujte dostupnosť DB, sieť a prístupové práva."
}
