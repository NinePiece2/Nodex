package inform

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type State struct {
	Key       []byte `json:"-"`
	Adopted   bool   `json:"adopted"`
	ConfigVer string `json:"cfgversion"`
	path      string
}

type stateFile struct {
	Key       string `json:"key"`
	Adopted   bool   `json:"adopted"`
	ConfigVer string `json:"cfgversion"`
}

func LoadState(path string, initialKey []byte) (*State, error) {
	if len(initialKey) != 16 {
		return nil, errors.New("initial state key must be 16 bytes")
	}
	state := &State{Key: append([]byte(nil), initialKey...), ConfigVer: "1", path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := SaveState(state); err != nil {
			return nil, err
		}
		return state, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state file: %w", err)
	}
	var stored stateFile
	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, fmt.Errorf("parse state file: %w", err)
	}
	key, err := hex.DecodeString(stored.Key)
	if err != nil || len(key) != 16 {
		return nil, errors.New("state file contains an invalid AES-128 key")
	}
	state.Key = key
	state.Adopted = stored.Adopted
	if stored.ConfigVer != "" {
		state.ConfigVer = stored.ConfigVer
	}
	if err := os.Chmod(path, 0600); err != nil {
		return nil, fmt.Errorf("restrict state file permissions: %w", err)
	}
	return state, nil
}

func SaveState(state *State) (resultErr error) {
	if state == nil || len(state.Key) != 16 {
		return errors.New("cannot save state without a valid AES-128 key")
	}
	dir := filepath.Dir(state.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return fmt.Errorf("restrict state directory permissions: %w", err)
	}
	data, err := json.MarshalIndent(stateFile{
		Key:       hex.EncodeToString(state.Key),
		Adopted:   state.Adopted,
		ConfigVer: state.ConfigVer,
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state file: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary state file: %w", err)
	}
	tmpName := tmp.Name()
	closed := false
	defer func() {
		if !closed {
			if err := tmp.Close(); err != nil {
				resultErr = errors.Join(resultErr, fmt.Errorf("close temporary state file: %w", err))
			}
		}
		if err := os.Remove(tmpName); err != nil && !errors.Is(err, os.ErrNotExist) {
			resultErr = errors.Join(resultErr, fmt.Errorf("remove temporary state file: %w", err))
		}
	}()
	if err := tmp.Chmod(0600); err != nil {
		return fmt.Errorf("restrict temporary state file permissions: %w", err)
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("write state file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("sync state file: %w", err)
	}
	err = tmp.Close()
	closed = true
	if err != nil {
		return fmt.Errorf("close state file: %w", err)
	}
	if err := os.Rename(tmpName, state.path); err != nil {
		return fmt.Errorf("replace state file: %w", err)
	}
	if err := os.Chmod(state.path, 0600); err != nil {
		return fmt.Errorf("restrict state file permissions: %w", err)
	}
	return nil
}
