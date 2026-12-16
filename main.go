package main

import (
	"fmt"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	zone "github.com/lrstanley/bubblezone/v2"

	"tren-tui/internal/records"
	"tren-tui/internal/sentences"
	"tren-tui/internal/ui"
)

func main() {
	zone.NewGlobal()
	defer zone.Close()

	var store *records.Store
	configDir := ""
	if path, err := records.DefaultPath(); err == nil {
		store = records.NewStore(path)
		configDir = filepath.Dir(path)
	}

	bank := sentences.NewBank(configDir)
	if err := bank.Load(); err != nil {
		fmt.Fprintln(os.Stderr, "трен: предупреждение:", err)
	}

	if err := bank.EnsureCustomFile(); err != nil {
		fmt.Fprintln(os.Stderr, "трен: предупреждение:", err)
	}

	cfg := ui.DefaultConfig(store)
	cfg.Bank = bank

	program := tea.NewProgram(ui.NewModel(cfg))
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "трен: ошибка запуска:", err)
		os.Exit(1)
	}
}
