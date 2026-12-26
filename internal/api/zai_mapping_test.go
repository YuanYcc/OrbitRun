package api

import (
	"testing"
)

// ParseZaiResponse - success:false path, invalid JSON path

func TestParseZaiResponse_SuccessFalse(t *testing.T) {
	data := []byte(`{"code": 401, "msg": "Unauthorized", "success": false, "data": {}}`)
	_, err := ParseZaiResponse(data)
	if err == nil {
		t.Fatal("expected error when success=false")
	}
	// Error should mention the code and message
	errMsg := err.Error()
	if errMsg == "" {
		t.Fatal("error message should not be empty")
	}
}

func TestParseZaiResponse_InvalidJSON(t *testing.T) {
	_, err := ParseZaiResponse([]byte(`{not valid json}`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestParseZaiResponse_SuccessFalseNonAuthError(t *testing.T) {
	data := []byte(`{"code": 500, "msg": "Internal Server Error", "success": false, "data": {}}`)
	_, err := ParseZaiResponse(data)
	if err == nil {
		t.Fatal("expected error when success=false with 500")
	}
}
