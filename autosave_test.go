package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestAutoSaveChecksumDetectsCorruption(t *testing.T) {
	data := SaveData{
		CurrentMap: "test-map",
		PlayerX:    12,
	}
	file, err := marshalAutoSaveData(data)
	if err != nil {
		t.Fatal(err)
	}

	var decoded SaveData
	if err := json.Unmarshal(file, &decoded); err != nil {
		t.Fatal(err)
	}
	if err := verifyAutoSaveChecksum(decoded); err != nil {
		t.Fatalf("valid autosave checksum rejected: %v", err)
	}

	corrupt := bytes.Replace(file, []byte("test-map"), []byte("fake-map"), 1)
	if bytes.Equal(corrupt, file) {
		t.Fatal("test data was not modified")
	}
	if err := json.Unmarshal(corrupt, &decoded); err != nil {
		t.Fatal(err)
	}
	if err := verifyAutoSaveChecksum(decoded); err == nil {
		t.Fatal("corrupt autosave passed checksum validation")
	}
}

func TestNewestAutoSaveUsesHighestGeneration(t *testing.T) {
	older := &SaveData{AutoSaveGeneration: 3}
	newer := &SaveData{AutoSaveGeneration: 4}
	if got := newestAutoSave([]*SaveData{newer, nil, older}); got != newer {
		t.Fatalf("newestAutoSave() = %#v, want generation %d", got, newer.AutoSaveGeneration)
	}
}
