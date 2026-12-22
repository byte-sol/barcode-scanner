package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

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
		for i := range info.Columns {
			if info.Columns[i].Name == "password_hash" || contains(info.PrimaryKey, info.Columns[i].Name) {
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

// selectList reads every cell as text. Postgres does the formatting, so the
// browser shows exactly what is stored, and a cell typed back in is cast to the
// column's own type on the way in.
func selectList(t tableInfo) string {
	parts := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		parts[i] = quoteIdent(c.Name) + "::text AS " + quoteIdent(c.Name)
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
	where := ""
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		var like []string
		for _, c := range table.Columns {
			if c.Type == "text" || c.Type == "character varying" {
				args = append(args, "%"+q+"%")
				like = append(like, quoteIdent(c.Name)+"::text ILIKE $"+strconv.Itoa(len(args)))
			}
		}
		if len(like) > 0 {
			where = " WHERE (" + strings.Join(like, " OR ") + ")"
		}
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

	var total int
	countSQL := fmt.Sprintf(`SELECT count(*) FROM %s%s`, quoteIdent(table.Name), where)
	if err := s.DB.Pool.QueryRow(r.Context(), countSQL, args[:len(args)-2]...).Scan(&total); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not count the table")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"table": table.Name, "page": page, "pageSize": pageSize,
		"total": total, "rows": records,
	})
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
		value, err := cellValue(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_VALUE", "value for "+name+" is not a string, number, boolean or null")
			return
		}
		names = append(names, quoteIdent(column.Name))
		args = append(args, value)
		placeholders = append(placeholders, "$"+strconv.Itoa(len(args))+"::"+column.Type)
	}

	sql := fmt.Sprintf(`INSERT INTO %s DEFAULT VALUES RETURNING %s`, quoteIdent(table.Name), selectList(table))
	if len(names) > 0 {
		sql = fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s) RETURNING %s`,
			quoteIdent(table.Name), strings.Join(names, ", "), strings.Join(placeholders, ", "), selectList(table))
	}
	rows, err := s.DB.Pool.Query(r.Context(), sql, args...)
	if err != nil {
		writeConstraintError(w, err)
		return
	}
	defer rows.Close()
	records, err := readRows(rows, table)
	if err != nil || len(records) == 0 {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "could not read the new row")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"row": records[0]})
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
	// remember it.
	if updated, ok := table.column("updated_at"); ok {
		if _, changed := req.Changes["updated_at"]; !changed && updated.Editable {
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
