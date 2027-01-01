package project

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// LocalSettings applies to this local registry and never enters shared history.
type LocalSettings struct {
	RecoverInterruptedUpdates bool `json:"recoverInterruptedUpdates"`
}

func (s *Service) Settings() (LocalSettings, error) {
	var settings LocalSettings
	data, err := os.ReadFile(filepath.Join(s.dir, ".settings.json"))
	if os.IsNotExist(err) {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	err = json.Unmarshal(data, &settings)
	return settings, err
}

func (s *Service) SaveSettings(settings LocalSettings) error {
	if err := writeStateFile(s.dir, ".settings.json", settings); err != nil {
		return err
	}
	return syncDirectory(s.dir)
}
