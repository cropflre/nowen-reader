package store

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidCursor is returned when a client passes a malformed or mismatched pagination cursor.
var ErrInvalidCursor = errors.New("invalid pagination cursor")

type comicListCursor struct {
	SortBy         string `json:"sb"`
	SortOrder      string `json:"so"`
	Val            string `json:"v,omitempty"`
	ValNull        bool   `json:"vn,omitempty"`
	IntVal         int64  `json:"iv,omitempty"`
	HasInt         bool   `json:"hi,omitempty"`
	Title          string `json:"t,omitempty"`
	ID             string `json:"id,omitempty"`
	Offset         int    `json:"off,omitempty"`
	IsOffset       bool   `json:"io,omitempty"`
	FallbackOffset int    `json:"fo,omitempty"`
}

// normalizeComicListSort canonicalizes sortBy and sortOrder across flat list,
// logical series shelf, bypass checks, and cursor encoding/decoding.
func normalizeComicListSort(sortBy, sortOrder string) (string, string) {
	sb := strings.TrimSpace(sortBy)
	switch sb {
	case "title", "addedAt", "updatedAt", "lastReadAt", "rating", "custom", "pageCount", "fileSize", "metadataSource":
	default:
		sb = "title"
	}
	so := "asc"
	if strings.EqualFold(strings.TrimSpace(sortOrder), "desc") {
		so = "desc"
	}
	return sb, so
}

func normalizeCursorSort(sortBy, sortOrder string) (string, string) {
	return normalizeComicListSort(sortBy, sortOrder)
}

func encodeComicCursor(cur comicListCursor) string {
	raw, err := json.Marshal(cur)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeComicCursor(token, expectedSortBy, expectedSortOrder string) (*comicListCursor, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return nil, fmt.Errorf("%w: base64 decode failed", ErrInvalidCursor)
	}
	var cur comicListCursor
	if err := json.Unmarshal(raw, &cur); err != nil {
		return nil, fmt.Errorf("%w: json decode failed", ErrInvalidCursor)
	}
	expSB, expSO := normalizeCursorSort(expectedSortBy, expectedSortOrder)
	if cur.SortBy != expSB || cur.SortOrder != expSO {
		return nil, fmt.Errorf("%w: sort mismatch", ErrInvalidCursor)
	}
	if cur.IsOffset {
		if cur.Offset < 0 {
			return nil, fmt.Errorf("%w: negative offset", ErrInvalidCursor)
		}
		return &cur, nil
	}
	if cur.ID == "" {
		return nil, fmt.Errorf("%w: missing id", ErrInvalidCursor)
	}
	return &cur, nil
}

// buildComicCursorCondition builds an exact keyset WHERE predicate matching GetAllComics's
// ORDER BY clause (including NULL ordering and tiebreak direction) so deep pagination
// executes as an O(log N) index seek instead of scanning OFFSET rows.
func buildComicCursorCondition(cur *comicListCursor, sortBy, sortDir, sortField string) (string, []interface{}, error) {
	if cur == nil || cur.IsOffset {
		return "", nil, nil
	}
	sb, _ := normalizeCursorSort(sortBy, sortDir)
	isDesc := strings.EqualFold(sortDir, "DESC")

	switch sb {
	case "title":
		if !isDesc {
			return `(c."titleSortKey", c."title", c."id") > (?, ?, ?)`,
				[]interface{}{cur.Val, cur.Title, cur.ID}, nil
		}
		// Leading <= predicate lets SQLite B-tree seek directly into Comic_lib_title_idx / Comic_titleSortKey_idx
		// instead of scanning from the top due to top-level OR.
		return `(c."titleSortKey" <= ? AND (c."titleSortKey" < ? OR (c."titleSortKey" = ? AND (c."title" < ? OR (c."title" = ? AND c."id" > ?)))))`,
			[]interface{}{cur.Val, cur.Val, cur.Val, cur.Title, cur.Title, cur.ID}, nil

	case "pageCount":
		if !isDesc {
			return `(c."pageCount", c."titleSortKey", c."id") > (?, ?, ?)`,
				[]interface{}{cur.IntVal, cur.Val, cur.ID}, nil
		}
		return `(c."pageCount" <= ? AND (c."pageCount" < ? OR (c."pageCount" = ? AND (c."titleSortKey" > ? OR (c."titleSortKey" = ? AND c."id" > ?)))))`,
			[]interface{}{cur.IntVal, cur.IntVal, cur.IntVal, cur.Val, cur.Val, cur.ID}, nil

	case "addedAt", "updatedAt", "metadataSource":
		if !isDesc {
			return fmt.Sprintf(`(%s, c."title", c."id") > (?, ?, ?)`, sortField),
				[]interface{}{cur.Val, cur.Title, cur.ID}, nil
		}
		return fmt.Sprintf(`(%[1]s <= ? AND (%[1]s < ? OR (%[1]s = ? AND (c."title" < ? OR (c."title" = ? AND c."id" > ?)))))`, sortField),
			[]interface{}{cur.Val, cur.Val, cur.Val, cur.Title, cur.Title, cur.ID}, nil

	case "custom", "fileSize":
		if !isDesc {
			return fmt.Sprintf(`(%s, c."title", c."id") > (?, ?, ?)`, sortField),
				[]interface{}{cur.IntVal, cur.Title, cur.ID}, nil
		}
		return fmt.Sprintf(`(%[1]s <= ? AND (%[1]s < ? OR (%[1]s = ? AND (c."title" < ? OR (c."title" = ? AND c."id" > ?)))))`, sortField),
			[]interface{}{cur.IntVal, cur.IntVal, cur.IntVal, cur.Title, cur.Title, cur.ID}, nil

	case "lastReadAt":
		// SQLite sorts NULL first in ASC and NULL last in DESC.
		if !isDesc {
			if cur.ValNull {
				return fmt.Sprintf(`(%[1]s IS NOT NULL OR (%[1]s IS NULL AND (c."title" > ? OR (c."title" = ? AND c."id" > ?))))`, sortField),
					[]interface{}{cur.Title, cur.Title, cur.ID}, nil
			}
			return fmt.Sprintf(`(%[1]s IS NOT NULL AND (%[1]s > ? OR (%[1]s = ? AND (c."title" > ? OR (c."title" = ? AND c."id" > ?)))))`, sortField),
				[]interface{}{cur.Val, cur.Val, cur.Title, cur.Title, cur.ID}, nil
		}
		if cur.ValNull {
			return fmt.Sprintf(`(%[1]s IS NULL AND (c."title" < ? OR (c."title" = ? AND c."id" > ?)))`, sortField),
				[]interface{}{cur.Title, cur.Title, cur.ID}, nil
		}
		return fmt.Sprintf(`(%[1]s IS NULL OR %[1]s < ? OR (%[1]s = ? AND (c."title" < ? OR (c."title" = ? AND c."id" > ?))))`, sortField),
			[]interface{}{cur.Val, cur.Val, cur.Title, cur.Title, cur.ID}, nil

	case "rating":
		if !isDesc {
			if cur.ValNull {
				return fmt.Sprintf(`(%[1]s IS NOT NULL OR (%[1]s IS NULL AND (c."title" > ? OR (c."title" = ? AND c."id" > ?))))`, sortField),
					[]interface{}{cur.Title, cur.Title, cur.ID}, nil
			}
			return fmt.Sprintf(`(%[1]s IS NOT NULL AND (%[1]s > ? OR (%[1]s = ? AND (c."title" > ? OR (c."title" = ? AND c."id" > ?)))))`, sortField),
				[]interface{}{cur.IntVal, cur.IntVal, cur.Title, cur.Title, cur.ID}, nil
		}
		if cur.ValNull {
			return fmt.Sprintf(`(%[1]s IS NULL AND (c."title" < ? OR (c."title" = ? AND c."id" > ?)))`, sortField),
				[]interface{}{cur.Title, cur.Title, cur.ID}, nil
		}
		return fmt.Sprintf(`(%[1]s IS NULL OR %[1]s < ? OR (%[1]s = ? AND (c."title" < ? OR (c."title" = ? AND c."id" > ?))))`, sortField),
			[]interface{}{cur.IntVal, cur.IntVal, cur.Title, cur.Title, cur.ID}, nil

	default:
		return "", nil, fmt.Errorf("%w: unsupported sort %s", ErrInvalidCursor, sb)
	}
}

func buildKeysetCursorFromRow(sortBy, sortOrder string, item ComicListItem, rawAddedAt, rawUpdatedAt, rawLastReadAt string, hasLastReadAt bool, fallbackOffset int) string {
	sb, so := normalizeCursorSort(sortBy, sortOrder)
	cur := comicListCursor{
		SortBy:         sb,
		SortOrder:      so,
		Title:          item.Title,
		ID:             item.ID,
		FallbackOffset: fallbackOffset,
	}
	switch sb {
	case "title":
		cur.Val = item.TitleSortKey
	case "pageCount":
		cur.IntVal = int64(item.PageCount)
		cur.HasInt = true
		cur.Val = item.TitleSortKey
	case "addedAt":
		cur.Val = rawAddedAt
	case "updatedAt":
		cur.Val = rawUpdatedAt
	case "metadataSource":
		cur.Val = item.MetadataSource
	case "custom":
		cur.IntVal = int64(item.SortOrder)
		cur.HasInt = true
	case "fileSize":
		cur.IntVal = item.FileSize
		cur.HasInt = true
	case "lastReadAt":
		if !hasLastReadAt {
			cur.ValNull = true
		} else {
			cur.Val = rawLastReadAt
		}
	case "rating":
		if item.Rating == nil {
			cur.ValNull = true
		} else {
			cur.IntVal = int64(*item.Rating)
			cur.HasInt = true
		}
	default:
		return ""
	}
	return encodeComicCursor(cur)
}

func buildOffsetCursor(sortBy, sortOrder string, nextOffset int) string {
	sb, so := normalizeCursorSort(sortBy, sortOrder)
	return encodeComicCursor(comicListCursor{
		SortBy:    sb,
		SortOrder: so,
		Offset:    nextOffset,
		IsOffset:  true,
	})
}
