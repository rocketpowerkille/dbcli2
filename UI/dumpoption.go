package UI

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	components "github.com/pclubiitk/dbcli/Components"
)

// DumpChoiceStep constants for dump option selection flow
const (
	DumpChoiceSelect = iota
	DumpPathInput
	DumpConfirm
)

func UpdateDumpOption(m Model, msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd

	// Initialize dump choice step if not set
	if m.DumpChoiceStep == 0 && m.WantDump == nil {
		m.DumpChoiceStep = DumpChoiceSelect
	}

	switch m.DumpChoiceStep {
	case DumpChoiceSelect:
		m, cmd = updateDumpChoiceSelection(m, msg)
	case DumpPathInput:
		m, cmd = updateDumpPathInput(m, msg)
	case DumpConfirm:
		m, cmd = updateDumpConfirm(m, msg)
	}

	return m, cmd
}

func updateDumpChoiceSelection(m Model, msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd

	// Create or update dump choice list
	if m.DumpChoiceList.Items() == nil {
		choices := []string{"✅ Yes - Create SQL dump file", "⏭️ No - Skip dump creation"}
		m.DumpChoiceList = components.CreateCompactList(choices, "🗂️ Dump Option", m.Width/2, 6)
	}

	m.DumpChoiceList, cmd = m.DumpChoiceList.Update(msg)

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "enter":
			if item, ok := m.DumpChoiceList.SelectedItem().(components.ListItem); ok {
				choice := item.Title()
				if strings.Contains(choice, "Yes") || strings.Contains(choice, "✅") {
					val := true
					m.WantDump = &val
					m.DumpChoiceStep = DumpPathInput

					// Initialize text input for dump path
					if m.DumpPathInp == nil {
						m.DumpPathInp = components.NewField()
					}
					m.DumpPathInp.SetValue("./migration_dump.sql")
					m.DumpPathInp.Focus()
				} else {
					val := false
					m.WantDump = &val
					m.DumpChoiceStep = DumpConfirm
				}
			}
		case "y", "Y":
			val := true
			m.WantDump = &val
			m.DumpChoiceStep = DumpPathInput
			if m.DumpPathInp == nil {
				m.DumpPathInp = components.NewField()
			}
			m.DumpPathInp.SetValue("./migration_dump.sql")
			m.DumpPathInp.Focus()
		case "n", "N":
			val := false
			m.WantDump = &val
			m.DumpChoiceStep = DumpConfirm
		}
	}

	return m, cmd
}

func updateDumpPathInput(m Model, msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd

	// Update text input
	m.DumpPathInp, cmd = m.DumpPathInp.Update(msg)

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "enter":
			path := strings.TrimSpace(m.DumpPathInp.Value())
			if path == "" {
				path = "./migration_dump.sql"
			}

			// Ensure .sql extension
			if !strings.HasSuffix(strings.ToLower(path), ".sql") {
				path += ".sql"
			}

			m.DumpPath = path
			m.DumpChoiceStep = DumpConfirm

		case "esc":
			// Go back to choice selection
			m.DumpChoiceStep = DumpChoiceSelect
			m.WantDump = nil
		}
	}

	return m, cmd
}

func updateDumpConfirm(m Model, msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "enter":
			// Move to next step (migration confirmation)
			m.Step = StepMigrationConfirm
			return m, nil
		case "esc", "backspace":
			// Go back to path input or choice selection
			if m.WantDump != nil && *m.WantDump {
				m.DumpChoiceStep = DumpPathInput
			} else {
				m.DumpChoiceStep = DumpChoiceSelect
				m.WantDump = nil
			}
		}
	}

	return m, nil
}

func ViewDumpOption(m Model) string {
	title := titleStyle.Render("🗂️ Data Dump Configuration")

	switch m.DumpChoiceStep {
	case DumpChoiceSelect:
		return viewDumpChoiceSelection(m, title)
	case DumpPathInput:
		return viewDumpPathInput(m, title)
	case DumpConfirm:
		return viewDumpConfirm(m, title)
	default:
		return viewDumpChoiceSelection(m, title)
	}
}

func viewDumpChoiceSelection(m Model, title string) string {
	subtitle := infoStyle.Render("Would you like to create a SQL dump file during migration?")

	benefits := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#00BFFF")).
		MarginTop(1).
		Render("Benefits: Backup • Review • Rollback • Audit trail")

	instructions := infoStyle.Render("↑/↓ Navigate • Enter ↵ Select • Y/N Quick choice")

	content := lipgloss.JoinVertical(lipgloss.Left,
		title,
		"",
		subtitle,
		benefits,
		"",
		m.DumpChoiceList.View(),
		"",
		instructions,
	)

	return lipgloss.Place(m.Width, m.Height,
		lipgloss.Center, lipgloss.Center, content)
}

func viewDumpPathInput(m Model, title string) string {
	subtitle := labelStyle.Render("Enter the path for your SQL dump file:")

	// Create a styled input box
	inputBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#7D56F4")).
		Padding(0, 1).
		Width(50).
		Render(m.DumpPathInp.View())

	// Show current path info
	currentPath := m.DumpPathInp.Value()
	if currentPath == "" {
		currentPath = "./migration_dump.sql"
	}

	pathInfo := infoStyle.Render(fmt.Sprintf("Full path: %s",
		filepath.Clean(currentPath)))

	tips := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#808080")).
		MarginTop(1).
		Render("💡 Tips:\n• Use .sql extension for proper syntax highlighting\n• Relative paths are relative to current directory\n• File will be created/overwritten if it exists")

	instructions := infoStyle.Render("Enter ↵ Confirm • Esc ← Back")

	content := lipgloss.JoinVertical(lipgloss.Left,
		title,
		"",
		subtitle,
		"",
		inputBox,
		"",
		pathInfo,
		tips,
		"",
		instructions,
	)

	return lipgloss.Place(m.Width, m.Height,
		lipgloss.Center, lipgloss.Center, content)
}

func viewDumpConfirm(m Model, title string) string {
	var summary string
	var icon string

	if m.WantDump != nil && *m.WantDump {
		icon = "✅"
		summary = fmt.Sprintf(`%s Dump Configuration Complete

📁 Dump file: %s
📊 Content: SQL INSERT/UPDATE statements
🔧 Format: Database-specific syntax
⚡ Created: During migration process

The dump file will contain executable SQL statements that can be used for:
• Backup and recovery
• Manual review of changes
• Rollback operations
• Audit trail`, icon, labelStyle.Render(m.DumpPath))
	} else {
		icon = "⏭️"
		summary = fmt.Sprintf(`%s Dump Creation Skipped

No SQL dump file will be created during migration.
You can still monitor the migration progress in real-time.

This option is suitable when:
• You have other backup mechanisms
• The migration is reversible
• Storage space is limited`, icon)
	}

	instructions := infoStyle.Render("Enter ↵ Continue to Migration • Esc ← Back")

	content := lipgloss.JoinVertical(lipgloss.Left,
		title,
		"",
		summary,
		"",
		instructions,
	)

	return lipgloss.Place(m.Width, m.Height,
		lipgloss.Center, lipgloss.Center, content)
}
