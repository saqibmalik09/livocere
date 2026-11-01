package api

import (
	"encoding/json"
	"testing"
)

func TestFlexInt16sAcceptsNumbersAndNumericStrings(t *testing.T) {
	var nums, strs flexInt16s
	if err := json.Unmarshal([]byte(`[11,22]`), &nums); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`["11","22"]`), &strs); err != nil {
		t.Fatal(err)
	}
	if len(nums) != 2 || nums[0] != 11 || nums[1] != 22 {
		t.Fatalf("numbers: %+v", nums)
	}
	if len(strs) != 2 || strs[0] != 11 || strs[1] != 22 {
		t.Fatalf("strings: %+v", strs)
	}
}
