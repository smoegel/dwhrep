package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

var defaultQueryTimeout = 300 * time.Second

type ReportParams struct {
	SN            string
	RemoteAddr    string
	PeriodRanges  []PeriodBound
	Epc           bool
}

type PeriodBound struct {
	From time.Time
	To   time.Time
}

var pccCdrColumns = []string{
	"date_start", "date_end", "duration", "imsi",
	"volume_up", "volume_down", "volume_commit", "apn",
	"rating_group", "whitelist", "whitelist_description", "offer_name",
	"bucket_id", "rule_base_name", "offer_instance_id", "balance_id",
	"sgsn_ip", "ggsn_ip", "mccmnc", "cell_id",
	"location_area_code", "session_id", "sequence_no", "pcc_component",
	"zone_id", "trigger_code", "charging_id", "pdp_address",
	"ra_output", "ra_modifier", "file_name", "date_dwh_create",
	"date_dwh_load", "date_dwh_run",
}

var epcCdrColumns = []string{
	"asr.served_sn AS MSISDN",
	"asr.served_imsi AS IMSI",
	"decode(asr.charging_characteristics,'0800','PoP','0100','PrP','0400','PrP','UNK') AS PXP",
	"asr.access_point_name_ni AS APN",
	"CASE WHEN substr(asr_con.rating_group,-1,1) = '9' THEN 'Offline_Gx' ELSE decode(asr_con.failure_handling_continue, NULL, 'Online', 'Offline') END AS Charging",
	"asr.date_start AS CDR_START_DATE",
	"asr.date_session_start AS SESSION_START_DATE",
	"asr.date_session_stop AS SESSION_STOP_DATE",
	"asr.DURATION AS CDR_DURATION",
	"asr_con.date_start AS RG_START_DATE",
	"asr_con.date_first_usage AS RG_FIRST_USAGE_DATE",
	"asr_con.date_last_usage AS RG_LAST_USAGE_DATE",
	"asr_con.time_usage AS RG_DURATION",
	"asr_con.rating_group AS RG",
	"asr_con.whitelist",
	"asr_con.charging_rule_base_name AS RULEBASE",
	"asr.record_id",
	"asr.charging_id",
	"asr.record_sequence_number AS CDR_SEQ",
	"asr_con.local_sequence_number AS RG_SEQ",
	"asr_con.data_volume_fbc_uplink AS UPLINK",
	"asr_con.data_volume_fbc_downlink AS DOWNLINK",
	"round((asr_con.data_volume_fbc_uplink + asr_con.data_volume_fbc_downlink)/1024/1024,2) AS TOTAL_MB",
	"asr.serving_node_plmn_identifier AS PLMN",
	"asr.rat_type",
	"asr.served_imei AS IMEI",
	"asr.record_type",
	"asr.pgw_address",
	"asr.serving_node_address AS SERVING_IP",
	"asr.pdp_pdn_type",
	"asr.served_pdp_pdn_address AS PDP_IP",
	"asr.dynamic_address_flag",
	"asr.record_opening_time_tz",
	"asr.cause_for_rec_closing",
	"asr.diagnostics",
	"asr.local_sequence_number AS CDR_LOCAL_SEQ",
	"asr.node_id",
	"asr.record_extensions",
	"asr.apn_selection_mode",
	"asr.ch_ch_selection_mode",
	"asr.ims_signaling_context",
	"asr.external_charging_id",
	"asr.ps_furnish_charging_info",
	"asr.ms_time_zone",
	"asr.ms_time_zone_dst",
	"asr.user_location_info_glt",
	"asr.user_location_info_cgi",
	"asr.user_location_info_sai",
	"asr.user_location_info_rai",
	"asr.user_location_info_tai",
	"asr.user_location_info_ecgi",
	"asr.user_location_info_lai",
	"asr.camel_charging_info",
	"asr.serving_node_type",
	"asr.served_mnnai_subscr_id_type",
	"asr.served_mnnai_subscr_id_data",
	"asr.start_time_tz",
	"asr.stop_time_tz",
	"asr.served_3gpp2_meid",
	"asr.pdn_connection_charging_id",
	"asr.imsi_unauthenticated_flag",
	"asr.user_csg_information",
	"asr.three_gpp2_user_location_info",
	"asr.served_pdp_pdn_address_ext",
	"asr.low_priority_indicator",
	"asr.dynamic_address_flag_ext",
	"asr.serving_node_ipv6_address",
	"asr.pgw_ipv6_address_used",
	"asr.twan_user_location_info",
	"asr.retransmission",
	"asr_con.result_code",
	"asr_con.time_of_first_usage_tz",
	"asr_con.time_of_last_usage_tz",
	"asr_con.service_condition_change",
	"asr_con.qos_info_neg_qci",
	"asr_con.qos_info_neg_mbr_ul",
	"asr_con.qos_info_neg_mbr_dl",
	"asr_con.qos_info_neg_gbr_ul",
	"asr_con.qos_info_neg_gbr_dl",
	"asr_con.qos_info_neg_arp",
	"asr_con.qos_info_neg_apn_aggr_mbr_ul",
	"asr_con.qos_info_neg_apn_aggr_mbr_dl",
	"asr_con.date_report",
	"asr_con.time_of_report_tz",
	"asr_con.service_identifier",
	"asr_con.ps_furnish_charging_info",
	"asr_con.af_record_information",
	"asr_con.user_location_info_glt",
	"asr_con.user_location_info_cgi",
	"asr_con.user_location_info_sai",
	"asr_con.user_location_info_rai",
	"asr_con.user_location_info_tai",
	"asr_con.user_location_info_ecgi",
	"asr_con.user_location_info_lai",
	"asr_con.service_specific_info",
	"asr_con.three_gpp2_user_location_info",
	"asr.ra_output CDR_RA_OUTPUT",
	"asr.ra_modifier CDR_RA_MODIF",
	"asr_con.ra_output RG_RA_OUTPUT",
	"asr_con.ra_modifier RG_RA_MODIF",
	"asr_con.file_name",
	"asr_con.date_dwh_create",
	"asr_con.date_dwh_load",
	"asr_con.date_dwh_run",
}

func GenerateReport(db *sql.DB, params ReportParams, queryTimeout time.Duration) ([]byte, error) {
	return GenerateReportWithOptions(db, params, queryTimeout, false)
}

func GenerateReportWithOptions(db *sql.DB, params ReportParams, queryTimeout time.Duration, logSQL bool) ([]byte, error) {
	f := excelize.NewFile()

	cdrSheet := "PCC_CDR"
	epcSheet := "EPC_CDR"

	f.SetSheetName("Sheet1", cdrSheet)
	if params.Epc {
		f.NewSheet(epcSheet)
	}

	alterSession(db)

	cdrCtx, cdrCancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cdrCancel()

	if err := loadCDR(cdrCtx, db, f, cdrSheet, params, logSQL); err != nil {
		return nil, fmt.Errorf("loadCDR: %w", err)
	}

	if params.Epc {
		ectx, ecancel := context.WithTimeout(context.Background(), queryTimeout)
		defer ecancel()
		if err := loadEpcCDR(ectx, db, f, epcSheet, params, logSQL); err != nil {
			return nil, fmt.Errorf("loadEpcCDR: %w", err)
		}
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("write to buffer error: %w", err)
	}

	return buf.Bytes(), nil
}

func alterSession(db *sql.DB) {
	_, err := db.Exec("alter session set NLS_DATE_FORMAT='YYYY-MM-DD HH24:MI:SS'")
	if err != nil {
		slog.Warn("ALTER SESSION failed", "err", err)
	}
}

func buildPeriodPredicate(periods []PeriodBound, col string, startBind int) (string, []interface{}) {
	if len(periods) == 0 {
		return "(1=1)", nil
	}

	conds := make([]string, 0, len(periods))
	args := make([]interface{}, 0, len(periods)*2)
	b := startBind
	for _, p := range periods {
		conds = append(conds, fmt.Sprintf("(%s >= :%d AND %s < :%d)", col, b, col, b+1))
		args = append(args, p.From, p.To)
		b += 2
	}

	return "(" + strings.Join(conds, " OR ") + ")", args
}

func parseDateRange(from, to string) []PeriodBound {
	fromDate, err := time.Parse("2.1.2006", from)
	if err != nil {
		slog.Warn("invalid from date", "val", from, "err", err)
		return nil
	}
	toDate, err := time.Parse("2.1.2006", to)
	if err != nil {
		slog.Warn("invalid to date", "val", to, "err", err)
		return nil
	}
	return []PeriodBound{{From: fromDate, To: toDate}}
}

func computePeriodsFromBillDay(billDay int, indices []int) []PeriodBound {
	now := time.Now()
	loc := now.Location()
	currMon := int(now.Month())
	currYear := now.Year()
	currDay := now.Day()

	if billDay < 1 || billDay > 28 {
		billDay = 1
	}

	if currDay < billDay {
		currMon--
		if currMon < 1 {
			currMon = 12
			currYear--
		}
	}

	var periods []PeriodBound
	for _, idx := range indices {
		if idx < 0 {
			continue
		}
		if idx == 0 {
			to := now
			from := time.Date(currYear, time.Month(currMon), billDay, 0, 0, 0, 0, loc)
			if from.After(to) {
				from = time.Date(currYear, time.Month(currMon-1), billDay, 0, 0, 0, 0, loc)
			}
			periods = append(periods, PeriodBound{From: from, To: to})
		} else {
			endMon := currMon - idx + 1
			endYear := currYear
			for endMon < 1 {
				endMon += 12
				endYear--
			}
			startMon := endMon - 1
			startYear := endYear
			if startMon < 1 {
				startMon = 12
				startYear--
			}
			to := time.Date(endYear, time.Month(endMon), billDay, 0, 0, 0, 0, loc)
			from := time.Date(startYear, time.Month(startMon), billDay, 0, 0, 0, 0, loc)
			periods = append(periods, PeriodBound{From: from, To: to})
		}
	}
	return periods
}

func normalizeSNForQuery(sn string) (string, error) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(sn, "+"))
	if trimmed == "" {
		return "", fmt.Errorf("subscriber number is empty")
	}

	var digits []rune
	for _, r := range trimmed {
		if r >= '0' && r <= '9' {
			digits = append(digits, r)
		}
	}
	if len(digits) < 9 {
		return "", fmt.Errorf("subscriber number must contain at least 9 digits")
	}
	if len(digits) > 9 {
		digits = digits[len(digits)-9:]
	}
	return string(digits), nil
}

func maybeLogQuery(name string, logSQL bool, sqlStr string, args []interface{}) {
	if logSQL {
		slog.Info(name, "sql", sqlStr, "args", args)
		return
	}
	slog.Info(name)
}

func loadCDR(ctx context.Context, db *sql.DB, f *excelize.File, sheet string, params ReportParams, logSQL bool) error {
	if len(params.PeriodRanges) == 0 {
		return fmt.Errorf("no valid periods provided")
	}

	snNorm, err := normalizeSNForQuery(params.SN)
	if err != nil {
		return fmt.Errorf("invalid subscriber number: %w", err)
	}

	condSQL, periodArgs := buildPeriodPredicate(params.PeriodRanges, "date_start", 2)
	columns := strings.Join(pccCdrColumns, ",")

	sqlStr := fmt.Sprintf(`SELECT %s FROM dwh_ods_cdrtool.ods_cdrt_pcc pcc
WHERE 1=1 AND served_sn = concat('421',substr(:1,-9,9)) AND %s ORDER BY date_start`,
		columns, condSQL)

	args := append([]interface{}{snNorm}, periodArgs...)
	maybeLogQuery("Loading CDRs", logSQL, sqlStr, args)

	rows, qerr := db.QueryContext(ctx, sqlStr, args...)
	if qerr != nil {
		return fmt.Errorf("CDR query error: %w", qerr)
	}
	defer rows.Close()

	headerStyle := createHeaderStyle(f)

	for i, name := range pccCdrColumns {
		cell := toCell(0, i)
		f.SetCellStr(sheet, cell, name)
		f.SetCellStyle(sheet, cell, cell, headerStyle)
		setColWidth(f, sheet, i, float64(len(name)+5))
	}

	rowIdx := 1
	colCount := len(pccCdrColumns)
	values := make([]interface{}, colCount)
	scanTargets := make([]interface{}, colCount)
	for i := range scanTargets {
		scanTargets[i] = &values[i]
	}

	for rows.Next() {
		if err := rows.Scan(scanTargets...); err != nil {
			return fmt.Errorf("CDR scan error: %w", err)
		}
		for c, v := range values {
			cell := toCell(rowIdx, c)
			if v != nil {
				f.SetCellStr(sheet, cell, fmt.Sprintf("%v", v))
			}
		}
		rowIdx++
	}

	lastCol := toColLetter(colCount - 1)
	autoFilterRange := fmt.Sprintf("A1:%s%d", lastCol, rowIdx)
	f.AutoFilter(sheet, autoFilterRange, []excelize.AutoFilterOptions{})
	freezePane(sheet, f, "A2")

	return nil
}

func loadEpcCDR(ctx context.Context, db *sql.DB, f *excelize.File, sheet string, params ReportParams, logSQL bool) error {
	if len(params.PeriodRanges) == 0 {
		return fmt.Errorf("no valid periods provided")
	}

	snNorm, err := normalizeSNForQuery(params.SN)
	if err != nil {
		return fmt.Errorf("invalid subscriber number: %w", err)
	}

	condSQL, periodArgs := buildPeriodPredicate(params.PeriodRanges, "asr_con.date_first_usage", 2)
	columns := strings.Join(epcCdrColumns, ",\n")

	sqlStr := fmt.Sprintf(`SELECT %s
FROM dwh_ods_cdrtool.ods_cdrt_asr_pgw asr
LEFT OUTER JOIN dwh_ods_cdrtool.ods_cdrt_asr_pgw_sd_cont asr_con
  ON (asr.record_id = asr_con.parent_id AND asr.date_start = asr_con.date_start)
WHERE 1=1 AND asr.served_sn = concat('421',substr(:1,-9,9)) AND %s
ORDER BY asr.date_session_start`,
		columns, condSQL)

	args := append([]interface{}{snNorm}, periodArgs...)
	maybeLogQuery("Loading EPC CDRs", logSQL, sqlStr, args)

	rows, qerr := db.QueryContext(ctx, sqlStr, args...)
	if qerr != nil {
		return fmt.Errorf("EPC CDR query error: %w", qerr)
	}
	defer rows.Close()

	headerStyle := createHeaderStyle(f)

	epcShort := make([]string, len(epcCdrColumns))
	for i, c := range epcCdrColumns {
		shortName := c
		if idx := strings.LastIndex(c, " AS "); idx > 0 {
			shortName = strings.TrimSpace(c[idx+4:])
		} else if idx := strings.LastIndex(c, " AS "); idx > 0 {
			shortName = strings.TrimSpace(c[idx+4:])
		}
		epcShort[i] = shortName
	}

	for i, name := range epcShort {
		cell := toCell(0, i)
		f.SetCellStr(sheet, cell, name)
		f.SetCellStyle(sheet, cell, cell, headerStyle)
		setColWidth(f, sheet, i, float64(len(name)+5))
	}

	rowIdx := 1
	colCount := len(epcCdrColumns)
	values := make([]interface{}, colCount)
	scanTargets := make([]interface{}, colCount)
	for i := range scanTargets {
		scanTargets[i] = &values[i]
	}

	for rows.Next() {
		if err := rows.Scan(scanTargets...); err != nil {
			return fmt.Errorf("EPC scan error: %w", err)
		}
		for c, v := range values {
			cell := toCell(rowIdx, c)
			if v != nil {
				f.SetCellStr(sheet, cell, fmt.Sprintf("%v", v))
			}
		}
		rowIdx++
	}

	lastCol := toColLetter(colCount - 1)
	autoFilterRange := fmt.Sprintf("A1:%s%d", lastCol, rowIdx)
	f.AutoFilter(sheet, autoFilterRange, []excelize.AutoFilterOptions{})
	freezePane(sheet, f, "A2")

	return nil
}

func createHeaderStyle(f *excelize.File) int {
	style, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{
			Color: "FFFFFF",
			Bold:  true,
		},
		Fill: excelize.Fill{
			Type:    "pattern",
			Pattern: 1,
			Color:   []string{"000000"},
		},
	})
	if err != nil {
		slog.Warn("header style error", "err", err)
		return 0
	}
	return style
}

func freezePane(sheet string, f *excelize.File, cell string) {
	col, row, err := excelize.CellNameToCoordinates(cell)
	if err != nil {
		return
	}
	f.SetPanes(sheet, &excelize.Panes{
		Freeze:      true,
		XSplit:      col - 1,
		YSplit:      row - 1,
		ActivePane:  "bottomLeft",
		TopLeftCell: cell,
	})
}

func setColWidth(f *excelize.File, sheet string, colIdx int, width float64) {
	colLetter := toColLetter(colIdx)
	if err := f.SetColWidth(sheet, colLetter, colLetter, width); err != nil {
		slog.Warn("set col width error", "col", colLetter, "err", err)
	}
}

func toColLetter(col int) string {
	letter := ""
	c := col
	for c >= 0 {
		letter = string(rune('A'+c%26)) + letter
		c = c/26 - 1
	}
	return letter
}

func toCell(row, col int) string {
	return fmt.Sprintf("%s%d", toColLetter(col), row+1)
}


