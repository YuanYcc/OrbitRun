package vault

import "encoding/json"

func encodeItems(items map[string]string) ([]byte, error) {
	if items == nil {
		items = map[string]string{}
	}
	return json.Marshal(items)
}

func decodeItems(plain []byte) (map[string]string, error) {
	if len(plain) == 0 {
		return map[string]string{}, nil
	}
	var items map[string]string
	if err := json.Unmarshal(plain, &items); err != nil {
		return nil, err
	}
	if items == nil {
		items = map[string]string{}
	}
	return items, nil
}
