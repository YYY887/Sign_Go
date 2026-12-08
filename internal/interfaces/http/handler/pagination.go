package handler

import (
	"net/http"
	"strconv"
)

type pageRequest struct {
	number int
	size   int
}

type pageMetadata struct {
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
	Total    int `json:"total"`
}

func readPage(w http.ResponseWriter, r *http.Request) (pageRequest, bool) {
	query := r.URL.Query()
	if !query.Has("page") && !query.Has("pageSize") {
		return pageRequest{}, true
	}
	page := pageRequest{number: 1, size: 20}
	var err error
	if query.Has("page") {
		page.number, err = strconv.Atoi(query.Get("page"))
		if err != nil || page.number < 1 {
			fail(w, http.StatusBadRequest, "页码必须为正整数")
			return pageRequest{}, false
		}
	}
	if query.Has("pageSize") {
		page.size, err = strconv.Atoi(query.Get("pageSize"))
		if err != nil || page.size < 1 || page.size > 100 {
			fail(w, http.StatusBadRequest, "每页条数必须在 1 到 100 之间")
			return pageRequest{}, false
		}
	}
	return page, true
}

func takePage[T any](all []T, request pageRequest) ([]T, pageMetadata) {
	total := len(all)
	if request.size == 0 {
		return all, pageMetadata{Page: 1, Total: total}
	}
	last := max(1, (total+request.size-1)/request.size)
	number := min(request.number, last)
	start := (number - 1) * request.size
	end := min(start+request.size, total)
	return all[start:end], pageMetadata{Page: number, PageSize: request.size, Total: total}
}

func writeList[T any](w http.ResponseWriter, items []T, page pageMetadata) {
	if page.PageSize == 0 {
		write(w, http.StatusOK, items)
		return
	}
	write(w, http.StatusOK, struct {
		pageMetadata
		Items []T `json:"items"`
	}{page, items})
}
