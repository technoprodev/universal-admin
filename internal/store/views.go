package store

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/dbschema"
	"github.com/technoprodev/universal-admin/internal/model"
)

// viewPlan is the joins and select list for a view. Each relation path gets
// one join, shared by every column reached through it.
type viewPlan struct {
	joins   []string          // " LEFT JOIN ..." clauses, in order
	aliases map[string]string // path key -> alias
	exprs   []string          // one select expression per view column
	labels  []string          // label expression per column, "" when it isn't a relation
	tables  []string          // table each column's value comes from
	base    *model.Table
	// aliasFor returns the alias of the table at the end of a path, adding
	// joins for any step not joined yet.
	aliasFor func(path []string) (string, *model.Table, error)
}

func (s *Store) planView(v *model.View) (*viewPlan, error) {
	base := s.Model.Table(v.Table)
	if base == nil {
		return nil, ErrNotFound
	}
	p := &viewPlan{aliases: map[string]string{"": "b"}, base: base}
	var aliasFor func(path []string) (string, *model.Table, error)
	aliasFor = func(path []string) (string, *model.Table, error) {
		if len(path) == 0 {
			return "b", base, nil
		}
		key := strings.Join(path, ">")
		parentAlias, parent, err := aliasFor(path[:len(path)-1])
		if err != nil {
			return "", nil, err
		}
		_, colName, _ := strings.Cut(path[len(path)-1], ".")
		c := parent.Column(colName)
		if c == nil || c.Relation == nil {
			return "", nil, fmt.Errorf("view path %s is broken", key)
		}
		target := s.Model.Table(c.Relation.Table)
		if alias, ok := p.aliases[key]; ok {
			return alias, target, nil
		}
		alias := "j" + strconv.Itoa(len(p.joins))
		p.aliases[key] = alias
		p.joins = append(p.joins, " LEFT JOIN "+s.db.Quote(target.Name)+" "+alias+" ON "+alias+"."+s.db.Quote(c.Relation.Key)+" = "+parentAlias+"."+s.db.Quote(colName))
		return alias, target, nil
	}
	p.aliasFor = aliasFor
	for _, vc := range v.Columns {
		alias, t, err := aliasFor(vc.Path)
		if err != nil {
			return nil, err
		}
		if vc.Aggregate != "" {
			// A total over the group: a number, never a link.
			p.exprs = append(p.exprs, s.aggregate(vc.Aggregate, alias+"."+s.db.Quote(vc.Column)))
			p.tables = append(p.tables, t.Name)
			p.labels = append(p.labels, "")
			continue
		}
		p.exprs = append(p.exprs, alias+"."+s.db.Quote(vc.Column))
		p.tables = append(p.tables, t.Name)
		label := ""
		if c := t.Column(vc.Column); c != nil && c.Relation != nil {
			path := append(append([]string{}, vc.Path...), t.Name+"."+vc.Column)
			la, _, err := aliasFor(path)
			if err != nil {
				return nil, err
			}
			label = la + "." + s.db.Quote(c.Relation.Display)
		}
		p.labels = append(p.labels, label)
	}
	return p, nil
}

// ViewList returns one page of a view. Search covers every text column of
// the view; sort takes a view column key such as "outlets.city".
func (s *Store) ViewList(ctx context.Context, name string, lp ListParams) (*ListResult, error) {
	var v *model.View
	for _, mv := range s.Model.Views {
		if mv.Name == name {
			v = mv
		}
	}
	if v == nil {
		return nil, ErrNotFound
	}
	if len(lp.Filters) > 0 || lp.Parent != nil {
		return nil, invalid("views support search and sort, not filters")
	}
	if v.GroupBy != nil {
		return s.groupList(ctx, v, lp)
	}
	p, err := s.planView(v)
	if err != nil {
		return nil, err
	}
	if !p.base.Permissions.Read {
		return nil, ErrForbidden
	}
	page, perPage, err := pageParams(lp)
	if err != nil {
		return nil, err
	}

	from := " FROM " + s.db.Quote(p.base.Name) + " b" + strings.Join(p.joins, "")
	where := s.db.NewQuery()
	if search := strings.TrimSpace(lp.Search); search != "" {
		var exprs []string
		for i, vc := range v.Columns {
			switch {
			case p.labels[i] != "":
				exprs = append(exprs, s.asText(p.labels[i]))
			case vc.Type == "string" || vc.Type == "text" || vc.Type == "enum":
				exprs = append(exprs, s.asText(p.exprs[i]))
			}
		}
		if len(exprs) > 0 {
			where.Write("(")
			for i, e := range exprs {
				if i > 0 {
					where.Write(" OR ")
				}
				where.Write(e, " ", s.db.Like(), " ").Arg("%" + db.EscapeLike(search) + "%").Write(s.db.LikeEscapeClause())
			}
			where.Write(")")
		}
	}
	whereSQL := ""
	if where.SQL() != "" {
		whereSQL = " WHERE " + where.SQL()
	}

	var total int64
	if err := s.db.SQL.QueryRowContext(ctx, "SELECT COUNT(*)"+from+whereSQL, where.Args...).Scan(&total); err != nil {
		return nil, s.dbError(err)
	}

	order := ""
	sortKey, desc := "", true
	if p.base.PrimaryKey != "" {
		order = " ORDER BY b." + s.db.Quote(p.base.PrimaryKey) + " DESC"
	}
	if lp.Sort != nil && lp.Sort.Column != "" {
		sortKey, desc = lp.Sort.Column, lp.Sort.Desc
		idx := -1
		for i, vc := range v.Columns {
			if vc.Key == sortKey {
				idx = i
			}
		}
		if idx < 0 {
			return nil, invalid("sort: no view column %q", sortKey)
		}
		expr := p.exprs[idx]
		if p.labels[idx] != "" {
			expr = p.labels[idx]
		}
		dir := " ASC"
		if desc {
			dir = " DESC"
		}
		order = " ORDER BY " + expr + dir
		// The key breaks ties, unless it is the sort itself: SQL Server
		// refuses a column twice in an ORDER BY.
		if key := "b." + s.db.Quote(p.base.PrimaryKey); p.base.PrimaryKey != "" && key != expr {
			order += ", " + key + dir
		}
	}

	sel := "SELECT "
	if p.base.PrimaryKey != "" {
		sel += "b." + s.db.Quote(p.base.PrimaryKey) + ", "
	} else {
		sel += "NULL, "
	}
	sel += strings.Join(p.exprs, ", ")
	for _, l := range p.labels {
		if l != "" {
			sel += ", " + l
		}
	}
	q := sel + from + whereSQL + s.db.Page(order, perPage, (page-1)*perPage)
	rows, err := s.db.SQL.QueryContext(ctx, q, where.Args...)
	if err != nil {
		return nil, s.dbError(err)
	}
	defer rows.Close()
	out := []Row{}
	nLabels := 0
	for _, l := range p.labels {
		if l != "" {
			nLabels++
		}
	}
	for rows.Next() {
		vals := make([]any, 1+len(p.exprs)+nLabels)
		ptrs := make([]any, len(vals))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, s.dbError(err)
		}
		r := Row{Values: map[string]any{}}
		if p.base.PrimaryKey != "" {
			r.ID = readValue(s.kind(p.base.Name, p.base.PrimaryKey), vals[0])
		}
		li := 1 + len(p.exprs)
		for i, vc := range v.Columns {
			r.Values[vc.Key] = readValue(s.kind(p.tables[i], vc.Column), vals[1+i])
			if p.labels[i] != "" {
				if lv := vals[li]; lv != nil {
					if r.Labels == nil {
						r.Labels = map[string]string{}
					}
					r.Labels[vc.Key] = fmt.Sprint(readValue("", lv))
				}
				li++
			}
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, s.dbError(err)
	}
	return &ListResult{Rows: out, Total: total, Page: page, PerPage: perPage}, nil
}

// aggregate is the SQL for a total. An average keeps two decimals, the same
// on every engine.
func (s *Store) aggregate(fn, expr string) string {
	switch fn {
	case "count":
		return "COUNT(*)"
	case "avg":
		return "CAST(AVG(" + expr + ") AS DECIMAL(30,2))"
	}
	return strings.ToUpper(fn) + "(" + expr + ")"
}

// groupList returns one page of a grouped view: a row per value of the
// group column, with its totals. Search covers the group's value; sort
// takes the group's key or a total's ("count", "sum(total)"), and starts at
// the biggest count.
// groupExprs is what a grouped view groups by: the column, and the name
// of the row it links to when it's a link ("" otherwise).
func (s *Store) groupExprs(p *viewPlan, g *model.ViewColumn) (group, label string, t *model.Table, err error) {
	alias, t, err := p.aliasFor(g.Path)
	if err != nil {
		return "", "", nil, err
	}
	group = alias + "." + s.db.Quote(g.Column)
	if c := t.Column(g.Column); c != nil && c.Relation != nil {
		la, _, err := p.aliasFor(append(append([]string{}, g.Path...), t.Name+"."+g.Column))
		if err != nil {
			return "", "", nil, err
		}
		label = la + "." + s.db.Quote(c.Relation.Display)
	}
	return group, label, t, nil
}

// ViewSQL is the query behind a view, written out for people to read (the
// Setup page shows it, to check or to take to the query page): each column
// under its label, a link by its name, one join per line, without the
// paging and search the list adds. "" when the view can't be planned.
func (s *Store) ViewSQL(v *model.View) string {
	p, err := s.planView(v)
	if err != nil {
		return ""
	}
	var cols []string
	groupBy := ""
	if g := v.GroupBy; g != nil {
		group, label, _, err := s.groupExprs(p, g)
		if err != nil {
			return ""
		}
		shown := group
		groupBy = "\nGROUP BY " + group
		if label != "" {
			shown = label
			groupBy += ", " + label
		}
		cols = append(cols, shown+" AS "+s.db.Quote(g.Label))
	}
	for i, e := range p.exprs {
		if p.labels[i] != "" {
			e = p.labels[i] // a link shows its row's name
		}
		cols = append(cols, e+" AS "+s.db.Quote(v.Columns[i].Label))
	}
	var b strings.Builder
	b.WriteString("SELECT " + strings.Join(cols, ",\n       "))
	b.WriteString("\nFROM " + s.db.Quote(p.base.Name) + " b")
	for _, j := range p.joins {
		b.WriteString("\n" + strings.TrimPrefix(j, " "))
	}
	b.WriteString(groupBy)
	return b.String()
}

func (s *Store) groupList(ctx context.Context, v *model.View, lp ListParams) (*ListResult, error) {
	p, err := s.planView(v)
	if err != nil {
		return nil, err
	}
	if !p.base.Permissions.Read {
		return nil, ErrForbidden
	}
	page, perPage, err := pageParams(lp)
	if err != nil {
		return nil, err
	}
	g := v.GroupBy
	group, label, gTable, err := s.groupExprs(p, g)
	if err != nil {
		return nil, err
	}
	groupBy := " GROUP BY " + group
	if label != "" {
		groupBy += ", " + label
	}

	from := " FROM " + s.db.Quote(p.base.Name) + " b" + strings.Join(p.joins, "")
	where := s.db.NewQuery()
	if search := strings.TrimSpace(lp.Search); search != "" {
		expr := label
		if expr == "" {
			expr = group
		}
		where.Write(s.asText(expr), " ", s.db.Like(), " ").Arg("%" + db.EscapeLike(search) + "%").Write(s.db.LikeEscapeClause())
	}
	whereSQL := ""
	if where.SQL() != "" {
		whereSQL = " WHERE " + where.SQL()
	}

	var total int64
	if err := s.db.SQL.QueryRowContext(ctx, "SELECT COUNT(*) FROM (SELECT "+group+from+whereSQL+groupBy+") g", where.Args...).Scan(&total); err != nil {
		return nil, s.dbError(err)
	}

	order := " ORDER BY " + group + " ASC"
	for i, vc := range v.Columns {
		if vc.Aggregate == "count" {
			order = " ORDER BY " + p.exprs[i] + " DESC, " + group + " ASC"
		}
	}
	if lp.Sort != nil && lp.Sort.Column != "" {
		expr := ""
		if lp.Sort.Column == g.Key {
			expr = group
			if label != "" {
				expr = label
			}
		}
		for i, vc := range v.Columns {
			if vc.Key == lp.Sort.Column {
				expr = p.exprs[i]
			}
		}
		if expr == "" {
			return nil, invalid("sort: no view column %q", lp.Sort.Column)
		}
		dir := " ASC"
		if lp.Sort.Desc {
			dir = " DESC"
		}
		order = " ORDER BY " + expr + dir
		if expr != group {
			order += ", " + group + " ASC"
		}
	}

	sel := "SELECT " + group
	if label != "" {
		sel += ", " + label
	}
	sel += ", " + strings.Join(p.exprs, ", ")
	q := sel + from + whereSQL + groupBy + s.db.Page(order, perPage, (page-1)*perPage)
	rows, err := s.db.SQL.QueryContext(ctx, q, where.Args...)
	if err != nil {
		return nil, s.dbError(err)
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		n := 1 + len(p.exprs)
		if label != "" {
			n++
		}
		vals := make([]any, n)
		ptrs := make([]any, n)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, s.dbError(err)
		}
		r := Row{Values: map[string]any{g.Key: readValue(s.kind(gTable.Name, g.Column), vals[0])}}
		at := 1
		if label != "" {
			if vals[1] != nil {
				r.Labels = map[string]string{g.Key: fmt.Sprint(readValue("", vals[1]))}
			}
			at = 2
		}
		for i, vc := range v.Columns {
			kind := s.kind(p.tables[i], vc.Column)
			switch vc.Aggregate {
			case "count":
				kind = dbschema.KindInt
			case "avg":
				kind = dbschema.KindDecimal
			}
			r.Values[vc.Key] = readValue(kind, vals[at+i])
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, s.dbError(err)
	}
	return &ListResult{Rows: out, Total: total, Page: page, PerPage: perPage}, nil
}
