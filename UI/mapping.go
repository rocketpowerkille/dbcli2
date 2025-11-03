package UI

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	components "github.com/pclubiitk/dbcli/Components"
)

// UpdateMapping handles the column mapping interface with improved UX
func UpdateMapping(m Model, msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd

	// Initialize mapping if not done
	if m.ColumnMapping == nil {
		m.ColumnMapping = make(map[string]string)
	}

	// Handle navigation between source columns needing mapping
	if m.CurrentMapIdx < len(m.SelectedSourceCols) {
		m.ColumnBeingMapped = m.SelectedSourceCols[m.CurrentMapIdx]
	}

	// Update destination column list
	m.DestColumnList, cmd = m.DestColumnList.Update(msg)

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "enter":
			// Map the current source column to selected destination column
			if item, ok := m.DestColumnList.SelectedItem().(components.ListItem); ok {
				destCol := item.Title()
				m.ColumnMapping[m.ColumnBeingMapped] = destCol
				m.CurrentMapIdx++

				// Check if all selected source columns are mapped
				if m.CurrentMapIdx >= len(m.SelectedSourceCols) {
					m.Step = StepDumpOption
				} else {
					m.ColumnBeingMapped = m.SelectedSourceCols[m.CurrentMapIdx]
				}
			}

		case "backspace":
			// Go back to previous mapping
			if m.CurrentMapIdx > 0 {
				m.CurrentMapIdx--
				prevCol := m.SelectedSourceCols[m.CurrentMapIdx]
				delete(m.ColumnMapping, prevCol)
				m.ColumnBeingMapped = prevCol
			}

		case "s":
			// Skip mapping (use same name)
			m.ColumnMapping[m.ColumnBeingMapped] = m.ColumnBeingMapped
			m.CurrentMapIdx++

			if m.CurrentMapIdx >= len(m.SelectedSourceCols) {
				m.Step = StepDumpOption
			} else {
				m.ColumnBeingMapped = m.SelectedSourceCols[m.CurrentMapIdx]
			}

		case "a":
			// Auto-map all remaining columns (use same names)
			for i := m.CurrentMapIdx; i < len(m.SelectedSourceCols); i++ {
				srcCol := m.SelectedSourceCols[i]
				m.ColumnMapping[srcCol] = srcCol
			}
			m.Step = StepDumpOption

		case "r":
			// Reset all mappings
			m.ColumnMapping = make(map[string]string)
			m.CurrentMapIdx = 0
			if len(m.SelectedSourceCols) > 0 {
				m.ColumnBeingMapped = m.SelectedSourceCols[0]
			}
		}
	}

	return m, cmd
}

func ViewMapping(m Model) string {
	// Main title
	title := titleStyle.Render("🔗 Column Mapping")

	// Current mapping progress
	currentMapping := ""
	if m.CurrentMapIdx < len(m.SelectedSourceCols) {
		currentMapping = fmt.Sprintf("Mapping: %s → ?",
			labelStyle.Render(m.ColumnBeingMapped))
	} else {
		currentMapping = labelStyle.Render("✅ All columns mapped!")
	}

	// Progress indicator
	progress := infoStyle.Render(fmt.Sprintf("Progress: %d / %d columns mapped",
		len(m.ColumnMapping), len(m.SelectedSourceCols)))

	// Show existing mappings
	mappingDisplay := ""
	if len(m.ColumnMapping) > 0 {
		mappingDisplay = renderMappingTable(m.ColumnMapping)
	}

	// Instructions
	instructions := []string{
		"↑/↓ Navigate • Enter ↵ Map • S Skip (same name)",
		"A Auto-map all • R Reset • Backspace ← Previous",
	}
	instructionText := infoStyle.Render(strings.Join(instructions, "\n"))

	// Destination columns list (only show if not finished)
	destList := ""
	if m.CurrentMapIdx < len(m.SelectedSourceCols) {
		destList = m.DestColumnList.View()
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		title,
		"",
		currentMapping,
		progress,
		"",
		mappingDisplay,
		"",
		destList,
		"",
		instructionText,
	)

	return lipgloss.Place(m.Width, m.Height,
		lipgloss.Center, lipgloss.Center, content)
}

// renderMappingTable creates a visual table of current mappings
func renderMappingTable(mappings map[string]string) string {
	if len(mappings) == 0 {
		return ""
	}

	tableStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#7D56F4")).
		Padding(1, 2)

	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#7D56F4"))

	var rows []string
	rows = append(rows, headerStyle.Render("Source Column → Destination Column"))
	rows = append(rows, strings.Repeat("─", 40))

	for src, dest := range mappings {
		row := fmt.Sprintf("%s → %s",
			labelStyle.Render(src),
			inputStyle.Render(dest))
		rows = append(rows, row)
	}

	return tableStyle.Render(strings.Join(rows, "\n"))
}
