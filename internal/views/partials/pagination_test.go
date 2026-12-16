package partials

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPageSizeOptions(t *testing.T) {
	p := PaginationAndSort{}

	// The default of the console is always offered, with the usual page sizes
	assert.Equal(t, []int{5, 10, 25, 50, 100}, p.PageSizeOptions(5))
	assert.Equal(t, []int{10, 25, 50, 100}, p.PageSizeOptions(10), "the default is not repeated")
	assert.Equal(t, []int{1, 10, 25, 50, 100}, p.PageSizeOptions(1), "a small default still shows more items")
	assert.Equal(t, []int{10, 25, 50, 100}, p.PageSizeOptions(0), "no default is offered")
}

func TestGetPaginationAndSortParams(t *testing.T) {
	p := PaginationAndSort{}
	p.GetPaginationAndSortParams("1", "25", "name", "asc", "", 5)
	assert.Equal(t, 1, p.CurrentPage)
	assert.Equal(t, 25, p.PageSize, "the page size of the request is used")

	// The page size is only used when it is a positive number: a page of 0 items can't
	// be rendered
	for _, pageSize := range []string{"", "0", "-3", "notanumber"} {
		p := PaginationAndSort{}
		p.GetPaginationAndSortParams("1", pageSize, "name", "asc", "", 5)
		assert.Equal(t, 5, p.PageSize, pageSize)
	}

	// A page that is too big is capped, so a request can't ask for thousands of rows
	p = PaginationAndSort{}
	p.GetPaginationAndSortParams("1", "100000", "name", "asc", "", 5)
	assert.Equal(t, maxPageSize, p.PageSize)

	// The page size of the pagination control is always one of the offered ones
	sizes := p.PageSizeOptions(5)
	assert.Contains(t, sizes, maxPageSize, "the largest page size can be chosen")
}
