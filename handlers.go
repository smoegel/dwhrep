package main

import (
	"database/sql"
	"fmt"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Server struct {
	db           *sql.DB
	cfg          *Config
	startupDBErr string
	appVersion   string
}

func NewServer(db *sql.DB, cfg *Config, startupDBErr string, appVersion string) *Server {
	return &Server{db: db, cfg: cfg, startupDBErr: startupDBErr, appVersion: appVersion}
}

func (s *Server) Run() error {
	listenHost := strings.TrimSpace(s.cfg.Server.Listen)
	if listenHost == "" {
		listenHost = "127.0.0.1"
	}
	if !isLoopbackHost(listenHost) {
		slog.Warn("non-loopback listen address requested, forcing localhost", "requested", listenHost)
		listenHost = "127.0.0.1"
	}

	addr := net.JoinHostPort(listenHost, strconv.Itoa(s.cfg.Server.Port))
	slog.Info("starting web server", "addr", addr)
	slog.Info("local-only mode enabled", "access", fmt.Sprintf("http://%s", addr), "note", "server is bound to loopback only")

	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleForm)
	mux.HandleFunc("/periods", s.handlePeriods)
	mux.HandleFunc("/report", s.handleReport)

	return http.ListenAndServe(addr, mux)
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) handleForm(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		s.handlePeriods(w, r)
		return
	}
	tmpl, err := template.ParseFiles("templates/form.html")
	if err != nil {
		slog.Error("template error", "err", err)
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}
	data := struct {
		DBError    string
		AppVersion string
	}{
		DBError:    s.startupDBErr,
		AppVersion: s.appVersion,
	}
	tmpl.Execute(w, data)
}

func (s *Server) handlePeriods(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		http.Error(w, "Databaza nie je dostupna. Skontrolujte heslo/autorizaciu a restartujte aplikaciu.", http.StatusServiceUnavailable)
		return
	}

	if r.Method != "POST" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	sn := strings.TrimSpace(r.FormValue("sn"))
	bdStr := strings.TrimSpace(r.FormValue("bd"))

	if sn == "" {
		http.Error(w, "Missing SN", http.StatusBadRequest)
		return
	}

	billDay := time.Now().Day()
	if bdStr != "" {
		if bd, err := strconv.Atoi(bdStr); err == nil && bd >= 1 && bd <= 28 {
			billDay = bd
		}
	}

	periods := generatePeriods(billDay)
	slog.Info("periods generated", "sn", sn, "billDay", billDay, "periods", periods)

	tmpl, err := template.ParseFiles("templates/periods.html")
	if err != nil {
		slog.Error("template error", "err", err)
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	data := struct {
		SN      string
		Periods []string
	}{
		SN:      sn,
		Periods: periods,
	}
	tmpl.Execute(w, data)
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		http.Error(w, "Databaza nie je dostupna. Skontrolujte heslo/autorizaciu a restartujte aplikaciu.", http.StatusServiceUnavailable)
		return
	}

	if r.Method != "POST" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		slog.Error("parse form error", "err", err)
	}

	sn := strings.TrimSpace(r.FormValue("sn"))
	epc := r.FormValue("epc") == "1"
	periodStrs := r.Form["periods"]

	if sn == "" || len(periodStrs) == 0 {
		http.Error(w, "Missing SN or periods", http.StatusBadRequest)
		return
	}

	var periodRanges []PeriodBound
	for _, ps := range periodStrs {
		pb := parsePeriodString(ps)
		if pb != nil {
			periodRanges = append(periodRanges, *pb)
		}
	}

	if len(periodRanges) == 0 {
		http.Error(w, "No valid periods", http.StatusBadRequest)
		return
	}
	if len(periodRanges) > 1 && epc {
		slog.Warn("EPC disabled because multiple periods were selected", "sn", sn, "periods", len(periodRanges))
		epc = false
	}

	remoteIP := r.RemoteAddr
	if idx := strings.LastIndex(remoteIP, ":"); idx > 0 {
		remoteIP = remoteIP[:idx]
	}

	params := ReportParams{
		SN:           sn,
		RemoteAddr:   remoteIP,
		PeriodRanges: periodRanges,
		Epc:          epc,
	}

	slog.Info("generating report", "sn", sn, "periods", len(periodRanges), "epc", epc)
	started := time.Now()

	timeout := defaultQueryTimeout
	if s.cfg.Database.QueryTimeout > 0 {
		timeout = time.Duration(s.cfg.Database.QueryTimeout) * time.Second
	}
	data, err := GenerateReportWithOptions(s.db, params, timeout, s.cfg.Logging.LogSQL)
	if err != nil {
		slog.Error("report generation error", "err", err)
		http.Error(w, fmt.Sprintf("Report generation failed: %v", err), http.StatusInternalServerError)
		return
	}

	filename := fmt.Sprintf("%s.xlsx", sn)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Write(data)
	slog.Info("report generated", "sn", sn, "epc", epc, "bytes", len(data), "duration_ms", time.Since(started).Milliseconds())
}

func parsePeriodString(s string) *PeriodBound {
	parts := strings.SplitN(s, "-", 2)
	if len(parts) != 2 {
		return nil
	}
	from, err := time.Parse("2.1.2006", strings.TrimSpace(parts[0]))
	if err != nil {
		return nil
	}
	to, err := time.Parse("2.1.2006", strings.TrimSpace(parts[1]))
	if err != nil {
		return nil
	}
	return &PeriodBound{From: from, To: to}
}

func generatePeriods(billDay int) []string {
	now := time.Now()
	year, month, _ := now.Date()

	sanitize := func(m int, y int) (int, int) {
		if m > 0 {
			return m, y
		}
		return 12, y - 1
	}

	var periods []string

	mday := now.Day()
	mon := int(month)
	yearCur := year

	tmp := fmt.Sprintf("%d.%d.%d", mday, mon, yearCur)

	if billDay > mday {
		mon--
		mon, yearCur = sanitize(mon, yearCur)
	} else {
		mon, yearCur = sanitize(mon, yearCur)
	}

	tmp = fmt.Sprintf("%d.%d.%d-%s", billDay, mon, yearCur, tmp)
	periods = append(periods, tmp)

	mday = billDay
	for i := 0; i < 5; i++ {
		tmp = fmt.Sprintf("%d.%d.%d", mday, mon, yearCur)
		mon--
		mon, yearCur = sanitize(mon, yearCur)
		tmp = fmt.Sprintf("%d.%d.%d-%s", billDay, mon, yearCur, tmp)
		periods = append(periods, tmp)
	}

	slog.Debug("Generated periods", "billDay", billDay, "periods", periods)
	return periods
}
