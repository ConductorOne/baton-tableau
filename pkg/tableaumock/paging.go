package tableaumock

import (
	"net/url"
	"strconv"
	"strings"
)

const (
	defaultPageSize = 100
	maxPageSize     = 1000
)

type page struct {
	number int
	size   int
}

func parsePage(q url.Values) (page, error) {
	p := page{number: 1, size: defaultPageSize}
	if q.Has("pageSize") {
		raw := q.Get("pageSize")
		n, err := strconv.Atoi(raw)
		switch {
		case err != nil:
			return p, errInvalidPageSize(raw, "paging param could not be parsed")
		case n <= 0:
			return p, errInvalidPageSize(raw, "paging param is less than 0")
		case n > maxPageSize:
			return p, errPageSizeTooLarge(raw)
		}
		p.size = n
	}
	if q.Has("pageNumber") {
		raw := q.Get("pageNumber")
		n, err := strconv.Atoi(raw)
		switch {
		case err != nil:
			return p, errInvalidPageNumber(raw, "paging param could not be parsed")
		case n <= 0:
			return p, errInvalidPageNumber(raw, "paging param is less than 0")
		}
		p.number = n
	}
	return p, nil
}

func paginate[T any](items []T, q url.Values) ([]T, wirePagination, error) {
	p, err := parsePage(q)
	if err != nil {
		return nil, wirePagination{}, err
	}
	total := len(items)
	start := (p.number - 1) * p.size
	if start >= total && (p.number != 1 || total != 0) {
		return nil, wirePagination{}, errInvalidPageNumber(strconv.Itoa(p.number),
			"The start index '"+strconv.Itoa(start)+"' is greater than or equal to the total count.")
	}
	end := min(start+p.size, total)
	pag := wirePagination{
		PageNumber:     strconv.Itoa(p.number),
		PageSize:       strconv.Itoa(p.size),
		TotalAvailable: strconv.Itoa(total),
	}
	return items[start:end], pag, nil
}

type filterFields[T any] map[string]func(T) string

type filterExpr struct {
	key    string
	values []string
}

func parseFilter[T any](raw string, fields filterFields[T]) ([]filterExpr, error) {
	if raw == "" {
		return nil, nil
	}
	var exprs []filterExpr
	for _, part := range splitFilter(raw) {
		key, rest, ok := strings.Cut(part, ":")
		if !ok {
			return nil, errFilterKey("Malformed filter key in query")
		}
		op, value, ok := strings.Cut(rest, ":")
		if !ok {
			return nil, errFilterKey("Malformed filter key in query")
		}
		if _, known := fields[key]; !known {
			return nil, errFilterKey(`Unknown filter key "` + key + `" in query`)
		}
		switch op {
		case "eq":
			exprs = append(exprs, filterExpr{key: key, values: []string{value}})
		case "in":
			inner, ok := strings.CutPrefix(value, "[")
			if !ok {
				return nil, errFilterOperator(key)
			}
			inner, ok = strings.CutSuffix(inner, "]")
			if !ok {
				return nil, errFilterOperator(key)
			}
			exprs = append(exprs, filterExpr{key: key, values: strings.Split(inner, ",")})
		default:
			return nil, errFilterOperator(key)
		}
	}
	return exprs, nil
}

func splitFilter(raw string) []string {
	var parts []string
	depth := 0
	start := 0
	for i, r := range raw {
		switch r {
		case '[':
			depth++
		case ']':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, raw[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, raw[start:])
}

func applyFilter[T any](items []T, q url.Values, fields filterFields[T]) ([]T, error) {
	exprs, err := parseFilter(q.Get("filter"), fields)
	if err != nil {
		return nil, err
	}
	if len(exprs) == 0 {
		return items, nil
	}
	var out []T
	for _, item := range items {
		if matchesAll(item, exprs, fields) {
			out = append(out, item)
		}
	}
	return out, nil
}

func matchesAll[T any](item T, exprs []filterExpr, fields filterFields[T]) bool {
	for _, e := range exprs {
		actual := fields[e.key](item)
		matched := false
		for _, v := range e.values {
			if strings.EqualFold(actual, v) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func listPage[T any](items []T, q url.Values, fields filterFields[T]) ([]T, wirePagination, error) {
	filtered, err := applyFilter(items, q, fields)
	if err != nil {
		return nil, wirePagination{}, err
	}
	return paginate(filtered, q)
}
