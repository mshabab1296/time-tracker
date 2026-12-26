package imports

import "testing"

func TestPreviewRowsReturnsEveryPage(t *testing.T) {
	rows := make([]Row, 45)
	for index := range rows {
		rows[index].SourceRow = index + 2
	}
	for page, wantLength := range []int{20, 20, 5} {
		got := previewRows(rows, page+1)
		if len(got) != wantLength {
			t.Fatalf("page %d: got %d rows, want %d", page+1, len(got), wantLength)
		}
		if got[0].SourceRow != page*previewPageSize+2 {
			t.Fatalf("page %d: got source row %d first", page+1, got[0].SourceRow)
		}
	}
	if got := previewRows(rows, 4); len(got) != 0 {
		t.Fatalf("page after last: got %d rows", len(got))
	}
}
