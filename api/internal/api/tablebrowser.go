package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/byte-sol/barcode-scanner/api/internal/db"
)

// The superadmin table browser. Everything it can touch is on this list, and
// every column it can touch is read from the catalogue at startup. A table or
// column name that arrives from the browser is only ever used as a lookup key,
// never pasted into SQL.
var browseableTables = []string{
	"companies", "users", "superadmins", "counters", "orders", "order_items", "order_users",
}

type columnInfo struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
	Editable bool   `json:"editable"`
	// Generated columns are filled by the server: a default, a trigger or the
	// counter. They are hidden from the add form and never typed by hand.
	Generated bool `json:"generated"`
}

// generatedColumns are the columns the server owns on every table. order_number
// is here because the order endpoint takes it from the company's counter; the
// table browser allocates it the same way when a new order does not name one.
var generatedColumns = map[string]bool{
	"id":            true,
	"created_at":    true,
	"updated_at":    true,
	"token_version": true,
	"last_login_at": true,
	"order_number":  true,
}

type tableInfo struct {
	Name       string       `json:"name"`
	PrimaryKey []string     `json:"primaryKey"`
	Columns    []columnInfo `json:"columns"`
}

func (t tableInfo) column(name string) (columnInfo, bool) {
	for _, c := range t.Columns {
		if c.Name == name {
			return c, true
		}
	}
	return columnInfo{}, false
}

// loadTableInfo builds the whitelist: for each table on the list, its primary
// key and its columns with their types.
func loadTableInfo(ctx context.Context, d *db.DB) ([]tableInfo, error) {
	tables := make([]tableInfo, 0, len(browseableTables))
	for _, name := range browseableTables {
		info := tableInfo{Name: name}

		rows, err := d.Pool.Query(ctx,
			`SELECT column_name, data_type, is_nullable
			   FROM information_schema.columns
			  WHERE table_schema = 'public' AND table_name = $1
			  ORDER BY ordinal_position`, name)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var column, dataType, nullable string
			if err := rows.Scan(&column, &dataType, &nullable); err != nil {
				rows.Close()
				return nil, err
			}
			info.Columns = append(info.Columns, columnInfo{
				Name: column, Type: dataType, Nullable: nullable == "YES", Editable: true,
			})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}

		keyRows, err := d.Pool.Query(ctx,
			`SELECT a.attname
			   FROM pg_index i
			   JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY (i.indkey)
			  WHERE i.indrelid = $1::regclass AND i.indisprimary
			  ORDER BY array_position(i.indkey, a.attnum)`, quoteIdent(name))
		if err != nil {
			return nil, err
		}
		for keyRows.Next() {
			var column string
			if err := keyRows.Scan(&column); err != nil {
				keyRows.Close()
				return nil, err
			}
			info.PrimaryKey = append(info.PrimaryKey, column)
		}
		keyRows.Close()

		// Primary key columns name a row, they are not editable, and a password
		// hash is never typed by hand: passwords go through the admin endpoints.
		// The generated columns are marked the same way, so an update cannot type
		// over a timestamp or a counter-owned number.
		for i := range info.Columns {
			name := info.Columns[i].Name
			if generatedColumns[name] {
				info.Columns[i].Generated = true
				info.Columns[i].Editable = false
			}
			if name == "password_hash" || contains(info.PrimaryKey, name) {
				info.Columns[i].Editable = false
			}
		}
		tables = append(tables, info)
	}
	return tables, nil
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// quoteIdent wraps an identifier in double quotes. Names still have to be on the
// whitelist before they get here; this only keeps a name like "order" legal.
func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (s *Server) tableInfo(name string) (tableInfo, bool) {
	for _, t := range s.tables {
		if t.Name == name {
			return t, true
		}
	}
	return tableInfo{}, false
}

// shopZoneSQL is the shop's timezone as a SQL literal. The console shows times
// in it, the same zone the order days are cut in.
const shopZoneSQL = "'Asia/Kolkata'"

// shownAs is the text a column is read as, and searched as. Postgres does the
// formatting, so the browser shows exactly what is stored, and a cell typed back
// in is cast to the column's own type on the way in.
//
// A timestamp with time zone is the one exception: it is shown as the shop's
// wall clock with the zone beside it, so the console reads like the shop's
// screens and not like a server in UTC. Those columns are generated and cannot
// be typed in or typed over, so no value ever travels back through this format.
// The search box matches the same string, so a timestamp is found the way it is
// read.
func shownAs(c columnInfo) string {
	if c.Type == "timestamp with time zone" {
		return "to_char(" + quoteIdent(c.Name) + " AT TIME ZONE " + shopZoneSQL +
			", 'YYYY-MM-DD HH24:MI:SS') || ' IST'"
	}
	return quoteIdent(c.Name) + "::text"
}

func selectList(t tableInfo) string {
	parts := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		parts[i] = shownAs(c) + " AS " + quoteIdent(c.Name)
	}
	return strings.Join(parts, ", ")
}

func (s *Server) handleListTables(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSuperadmin(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tables": s.tables})
}

// handleBrowseTable returns one page of rows, optionally filtered and ordered.
func (s *Server) handleBrowseTable(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSuperadmin(w, r); !ok {
		return
	}
	table, ok := s.tableInfo(r.PathValue("table"))
	if !ok {
		writeError(w, http.StatusNotFound, "UNKNOWN_TABLE", "no such table")
		return
	}
	page, pageSize := pageParams(r)

	args := []any{}
	conditions := []string{}
	// The search box matches every column, not only the text ones: an id, an
	// order number or a timestamp is exactly what a superadmin pastes in. Each
	// column is matched as the text it is shown as, case-insensitively, and a
	// typed % or _ stays a literal character.
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		like := make([]string, 0, len(table.Columns))
		for _, c := range table.Columns {
			args = append(args, "%"+likeEscape(q)+"%")
			like = append(like, shownAs(c)+` ILIKE $`+strconv.Itoa(len(args))+` ESCAPE '\'`)
		}
		if len(like) > 0 {
			conditions = append(conditions, "("+strings.Join(like, " OR ")+")")
		}
	}
	filtered, err := filterClause(table, r.URL.Query(), &args)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error())
		return
	}
	conditions = append(conditions, filtered...)
	where := ""
	if len(conditions) > 0 {
		where = " WHERE " + strings.Join(conditions, " AND ")
	}

	orderBy := strings.TrimSpace(r.URL.Query().Get("orderBy"))
	orderColumn, ok := table.column(orderBy)
	if !ok {
		orderColumn = columnInfo{Name: table.PrimaryKey[0]}
	}
	direction := "ASC"
	if strings.EqualFold(r.URL.Query().Get("dir"), "desc") {
		direction = "DESC"
	}

	// Two counts in one statement: the rows the filter keeps, and the whole
	// table, so the browser can say how many rows the filter hid.
	var total, tableTotal int
	countSQL := fmt.Sprintf(`SELECT count(*), count(*) FROM %s`, quoteIdent(table.Name))
	if where != "" {
		countSQL = fmt.Sprintf(`SELECT count(*) FILTER (WHERE %s), count(*) FROM %s`,
			strings.Join(conditions, " AND "), quoteIdent(table.Name))
	}
	if err := s.DB.Pool.QueryRow(r.Context(), countSQL, args...).Scan(&total, &tableTotal); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not count the table")
		return
	}

	args = append(args, pageSize, (page-1)*pageSize)
	sql := fmt.Sprintf(`SELECT %s FROM %s%s ORDER BY %s %s LIMIT $%d OFFSET $%d`,
		selectList(table), quoteIdent(table.Name), where,
		quoteIdent(orderColumn.Name), direction, len(args)-1, len(args))

	rows, err := s.DB.Pool.Query(r.Context(), sql, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the table")
		return
	}
	defer rows.Close()
	records, err := readRows(rows, table)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the table")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"table": table.Name, "page": page, "pageSize": pageSize,
		"total": total, "tableTotal": tableTotal, "rows": records,
	})
}

// filterClause turns the browser's filter bar into SQL. One control is one query
// parameter: f.<column> for a text match or a yes/no, f.<column>.min and .max
// for a number, f.<column>.from and .to for a date. Every value is checked
// against its column's type here, so a wrong value is a 400 and never a
// database error, and a column that is not on the table is refused.
func filterClause(table tableInfo, query url.Values, args *[]any) ([]string, error) {
	parts := []string{}
	for key, values := range query {
		if !strings.HasPrefix(key, "f.") {
			continue
		}
		name := strings.TrimPrefix(key, "f.")
		op := ""
		if dot := strings.LastIndex(name, "."); dot > 0 {
			if suffix := name[dot+1:]; suffix == "min" || suffix == "max" || suffix == "from" || suffix == "to" {
				op = suffix
				name = name[:dot]
			}
		}
		value := strings.TrimSpace(values[0])
		if value == "" {
			continue
		}
		column, ok := table.column(name)
		if !ok {
			return nil, fmt.Errorf("no column %s to filter on", name)
		}
		placeholder := "$" + strconv.Itoa(len(*args)+1)
		switch {
		case column.Type == "boolean":
			if op != "" {
				return nil, fmt.Errorf("%s is a yes/no column", name)
			}
			if _, err := strconv.ParseBool(value); err != nil {
				return nil, fmt.Errorf("%s takes true or false", name)
			}
			*args = append(*args, value)
			parts = append(parts, quoteIdent(name)+" = "+placeholder+"::boolean")
		case isNumericType(column.Type):
			if op == "from" || op == "to" {
				return nil, fmt.Errorf("%s takes a minimum and a maximum", name)
			}
			if _, err := strconv.ParseFloat(value, 64); err != nil {
				return nil, fmt.Errorf("%s takes a number", name)
			}
			*args = append(*args, value)
			switch op {
			case "min":
				parts = append(parts, quoteIdent(name)+" >= "+placeholder+"::numeric")
			case "max":
				parts = append(parts, quoteIdent(name)+" <= "+placeholder+"::numeric")
			default:
				parts = append(parts, quoteIdent(name)+" = "+placeholder+"::numeric")
			}
		case isDateType(column.Type):
			if op == "min" || op == "max" {
				return nil, fmt.Errorf("%s takes a date range", name)
			}
			if _, err := time.Parse("2006-01-02", value); err != nil {
				return nil, fmt.Errorf("%s takes a date like 2026-12-01", name)
			}
			*args = append(*args, value)
			// A day picked in the filter is the shop's day, the same one the cell
			// shows: midnight to midnight in Asia/Kolkata. A plain timestamp has
			// no zone to convert, so it is compared as it is stored.
			if column.Type == "timestamp with time zone" {
				if op == "to" {
					parts = append(parts, quoteIdent(name)+" < (("+placeholder+"::date + 1)::timestamp AT TIME ZONE "+shopZoneSQL+")")
				} else {
					parts = append(parts, quoteIdent(name)+" >= ("+placeholder+"::timestamp AT TIME ZONE "+shopZoneSQL+")")
				}
				continue
			}
			if op == "to" {
				// A day picked in the filter includes that whole day.
				parts = append(parts, quoteIdent(name)+" < "+placeholder+"::date + 1")
			} else {
				parts = append(parts, quoteIdent(name)+" >= "+placeholder+"::date")
			}
		default:
			if op != "" {
				return nil, fmt.Errorf("%s takes a text match", name)
			}
			*args = append(*args, "%"+likeEscape(value)+"%")
			parts = append(parts, quoteIdent(name)+`::text ILIKE `+placeholder+` ESCAPE '\'`)
		}
	}
	// Map order is random and the placeholders are numbered as they were built,
	// so keep the parts in one fixed order and the arguments line up.
	sort.Strings(parts)
	return parts, nil
}

func isNumericType(name string) bool {
	switch name {
	case "smallint", "integer", "bigint", "numeric", "decimal", "real", "double precision":
		return true
	}
	return false
}

func isDateType(name string) bool {
	return name == "date" || strings.HasPrefix(name, "timestamp")
}

// likeEscape makes a typed % or _ a literal character instead of a wildcard.
func likeEscape(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, "%", `\%`)
	return strings.ReplaceAll(value, "_", `\_`)
}

// rowsLike is the part of pgx.Rows readRows uses.
type rowsLike interface {
	Next() bool
	Values() ([]any, error)
	Err() error
}

func readRows(rows rowsLike, table tableInfo) ([]map[string]any, error) {
	records := []map[string]any{}
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return nil, err
		}
		record := map[string]any{}
		for i, c := range table.Columns {
			if i < len(values) {
				record[c.Name] = values[i]
			}
		}
		records = append(records, record)
	}
	return records, rows.Err()
}

// cellValue turns one JSON cell into the text Postgres will cast to the column
// type, or nil for NULL.
func cellValue(raw json.RawMessage) (*string, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("empty value")
	}
	var v any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	switch typed := v.(type) {
	case nil:
		return nil, nil
	case string:
		return &typed, nil
	case json.Number:
		text := typed.String()
		return &text, nil
	case bool:
		text := "false"
		if typed {
			text = "true"
		}
		return &text, nil
	default:
		return nil, fmt.Errorf("unsupported value")
	}
}

type rowKey map[string]json.RawMessage

type insertRowRequest struct {
	Values map[string]json.RawMessage `json:"values"`
}

// handleInsertRow adds one row. Columns it does not name take their defaults.
func (s *Server) handleInsertRow(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSuperadmin(w, r); !ok {
		return
	}
	table, ok := s.tableInfo(r.PathValue("table"))
	if !ok {
		writeError(w, http.StatusNotFound, "UNKNOWN_TABLE", "no such table")
		return
	}
	var req insertRowRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	names := make([]string, 0, len(req.Values))
	args := make([]any, 0, len(req.Values))
	placeholders := make([]string, 0, len(req.Values))
	for name, raw := range req.Values {
		column, ok := table.column(name)
		if !ok {
			writeError(w, http.StatusBadRequest, "UNKNOWN_COLUMN", "no column "+name+" in "+table.Name)
			return
		}
		// A new row may set its own primary key, but a password hash is never
		// typed into a grid: passwords go through the admin endpoints.
		if column.Name == "password_hash" {
			writeError(w, http.StatusBadRequest, "COLUMN_READ_ONLY", column.Name+" cannot be set here")
			return
		}
		// A generated column is the server's: an id, a timestamp, a token
		// version. A value sent for one is refused rather than quietly ignored,
		// so nobody believes they set it. order_number is the exception below.
		if column.Generated && column.Name != "order_number" {
			writeError(w, http.StatusBadRequest, "COLUMN_READ_ONLY", column.Name+" is set by the server")
			return
		}
		value, err := cellValue(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_VALUE", "value for "+name+" is not a string, number, boolean or null")
			return
		}
		names = append(names, quoteIdent(column.Name))
		args = append(args, value)
		placeholders = append(placeholders, "$"+strconv.Itoa(len(args))+"::"+column.Type)
	}

	// An order without a number takes the next one from its company's counter,
	// inside this transaction, exactly as the order endpoint does: a failed
	// insert never burns a number and the counter never drifts. A number the
	// caller does send is kept, and the unique index refuses a duplicate.
	allocateNumber := false
	if table.Name == "orders" && !namesContain(names, "order_number") {
		companyKey := ""
		if raw, ok := req.Values["company_key"]; ok {
			if value, err := cellValue(raw); err == nil && value != nil {
				companyKey = *value
			}
		}
		if strings.TrimSpace(companyKey) == "" {
			writeError(w, http.StatusBadRequest, "INVALID_VALUE", "company_key is required to number an order")
			return
		}
		allocateNumber = true
	}

	var record map[string]any
	err := s.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		if allocateNumber {
			var number int64
			if err := tx.QueryRow(r.Context(),
				`INSERT INTO counters (company_key, kind, last_value) VALUES ($1, 'order', 1)
				 ON CONFLICT (company_key, kind)
				 DO UPDATE SET last_value = counters.last_value + 1, updated_at = now()
				 RETURNING last_value`,
				args[namesIndex(names, "company_key")]).Scan(&number); err != nil {
				return err
			}
			names = append(names, quoteIdent("order_number"))
			args = append(args, number)
			placeholders = append(placeholders, "$"+strconv.Itoa(len(args))+"::bigint")
		}

		sql := fmt.Sprintf(`INSERT INTO %s DEFAULT VALUES RETURNING %s`, quoteIdent(table.Name), selectList(table))
		if len(names) > 0 {
			sql = fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s) RETURNING %s`,
				quoteIdent(table.Name), strings.Join(names, ", "), strings.Join(placeholders, ", "), selectList(table))
		}
		rows, err := tx.Query(r.Context(), sql, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		records, err := readRows(rows, table)
		if err != nil {
			return err
		}
		if len(records) == 0 {
			return fmt.Errorf("the new row could not be read back")
		}
		record = records[0]
		return nil
	})
	if err != nil {
		writeConstraintError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"row": record})
}

// namesContain reports whether a column is already in the insert, so the order
// number is only allocated when the caller did not name one.
func namesContain(names []string, column string) bool {
	for _, name := range names {
		if name == quoteIdent(column) {
			return true
		}
	}
	return false
}

// namesIndex returns the position of a column in the insert's arguments.
func namesIndex(names []string, column string) int {
	for i, name := range names {
		if name == quoteIdent(column) {
			return i
		}
	}
	return -1
}

type updateRowRequest struct {
	Key     map[string]json.RawMessage `json:"key"`
	Changes map[string]json.RawMessage `json:"changes"`
}

// handleUpdateRow changes the named cells of the row named by its full primary
// key.
func (s *Server) handleUpdateRow(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSuperadmin(w, r); !ok {
		return
	}
	table, ok := s.tableInfo(r.PathValue("table"))
	if !ok {
		writeError(w, http.StatusNotFound, "UNKNOWN_TABLE", "no such table")
		return
	}
	var req updateRowRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	if len(req.Changes) == 0 {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "changes is empty")
		return
	}
	args := []any{}
	sets := []string{}
	for name, raw := range req.Changes {
		column, ok := table.column(name)
		if !ok {
			writeError(w, http.StatusBadRequest, "UNKNOWN_COLUMN", "no column "+name+" in "+table.Name)
			return
		}
		if !column.Editable {
			writeError(w, http.StatusBadRequest, "COLUMN_READ_ONLY", column.Name+" cannot be changed here")
			return
		}
		value, err := cellValue(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_VALUE", "value for "+name+" is not a string, number, boolean or null")
			return
		}
		args = append(args, value)
		sets = append(sets, quoteIdent(column.Name)+" = $"+strconv.Itoa(len(args))+"::"+column.Type)
	}
	// The API owns updated_at everywhere else, so the browser does not have to
	// remember it. It is a generated column now, so this is the only way it moves.
	if _, ok := table.column("updated_at"); ok {
		if _, changed := req.Changes["updated_at"]; !changed {
			sets = append(sets, quoteIdent("updated_at")+" = now()")
		}
	}

	where, ok, err := keyClause(table, req.Key, &args)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_KEY", err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_KEY", "key must name every primary key column")
		return
	}

	sql := fmt.Sprintf(`UPDATE %s SET %s WHERE %s RETURNING %s`,
		quoteIdent(table.Name), strings.Join(sets, ", "), where, selectList(table))
	rows, err := s.DB.Pool.Query(r.Context(), sql, args...)
	if err != nil {
		writeConstraintError(w, err)
		return
	}
	defer rows.Close()
	records, err := readRows(rows, table)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the row")
		return
	}
	if len(records) == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "row not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"row": records[0]})
}

type deleteRowRequest struct {
	Key map[string]json.RawMessage `json:"key"`
}

// handleDeleteRow removes one row. A row other rows still point at comes back as
// a foreign key error, shown as it is.
func (s *Server) handleDeleteRow(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireSuperadmin(w, r); !ok {
		return
	}
	table, ok := s.tableInfo(r.PathValue("table"))
	if !ok {
		writeError(w, http.StatusNotFound, "UNKNOWN_TABLE", "no such table")
		return
	}
	var req deleteRowRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "request body is not valid JSON")
		return
	}
	args := []any{}
	where, ok, err := keyClause(table, req.Key, &args)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_KEY", err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_KEY", "key must name every primary key column")
		return
	}
	tag, err := s.DB.Pool.Exec(r.Context(),
		fmt.Sprintf(`DELETE FROM %s WHERE %s`, quoteIdent(table.Name), where), args...)
	if err != nil {
		writeConstraintError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "row not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// keyClause builds "pk1 = $1::uuid AND pk2 = $2::text" from the primary key and
// the key object the browser sent.
func keyClause(table tableInfo, key map[string]json.RawMessage, args *[]any) (string, bool, error) {
	if len(key) != len(table.PrimaryKey) {
		return "", false, nil
	}
	parts := []string{}
	for _, name := range table.PrimaryKey {
		raw, ok := key[name]
		if !ok {
			return "", false, nil
		}
		column, _ := table.column(name)
		value, err := cellValue(raw)
		if err != nil || value == nil {
			return "", false, fmt.Errorf("primary key column %s needs a value", name)
		}
		*args = append(*args, value)
		parts = append(parts, quoteIdent(name)+" = $"+strconv.Itoa(len(*args))+"::"+column.Type)
	}
	return strings.Join(parts, " AND "), true, nil
}

// writeConstraintError shows the database's own message for a refused write.
func writeConstraintError(w http.ResponseWriter, err error) {
	switch {
	case db.IsForeignKey(err):
		writeError(w, http.StatusConflict, "FK_VIOLATION", db.Describe(err))
	case db.IsUnique(err):
		writeError(w, http.StatusConflict, "DUPLICATE", db.Describe(err))
	case db.IsCheck(err):
		writeError(w, http.StatusConflict, "CONSTRAINT", db.Describe(err))
	default:
		writeError(w, http.StatusConflict, "CONSTRAINT", db.Describe(err))
	}
}
