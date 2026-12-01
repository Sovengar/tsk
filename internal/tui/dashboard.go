package tui

import (
	"fmt"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
	"tsk/internal/tui/bordered"
)

// dashboardChrome is the height of the dashboard box that is not columns:
// top and bottom borders, projects line and separator.
const dashboardChrome = 4

// dashboardTeamHeader is the number of lines the Team Workload header takes.
const dashboardTeamHeader = 3

// dashStatusLabelWidth is how much of a status fits in the Overview column.
// The format's "%-14s" reserves the slot; truncating here keeps a long name
// from overflowing the bar that goes behind it.
const dashStatusLabelWidth = 14

// dashboardActiveHeader is the number of lines the Active header takes.
const dashboardActiveHeader = 2

// dashBarRoom is the widest the bars of the Overview can get. It is a fixed
// room and not the free width of the column: the column is sized by its
// longest line, so a bar that grew with the count would size the column and
// take the width away from the task titles.
const dashBarRoom = 20

// renderDashboard renders the Dashboard view within the available height.
func (m *Model) renderDashboard(maxHeight int) string {
	w := m.width

	// Rows available for the two columns.
	colLines := maxHeight - dashboardChrome
	colLines = max(colLines, 3)

	// Projects line with selection indicator
	projectsLine := m.renderProjectsLine(m.dashSelectedProjectName())

	// Separator
	sep := styleSep.Render(strings.Repeat("─", w-4))

	// Filter by selected project if any
	selectedProject := ""
	if p := m.selectedDashProject(); p != nil {
		selectedProject = p.Name
	}

	// Stats section
	overviewLines := []string{}
	overviewLines = append(overviewLines, styleColumnHeader.Render("Overview"))
	overviewLines = append(overviewLines, "")

	totalActive, totalDone, totalCancelled, byStatus := dashStatusCounts(m.tasks, selectedProject)

	overviewLines = append(overviewLines, fmt.Sprintf("  Total         %d", totalActive+totalDone+totalCancelled))

	// Build status bars from project workflows
	statusOrder := m.mergedWorkflow()

	// The largest count is the one that fills the room; the rest are drawn
	// against it.
	largest := 0
	for _, status := range statusOrder {
		largest = max(largest, byStatus[status])
	}

	for _, status := range statusOrder {
		// The count comes out of a map of counters, so it cannot be
		// negative: the comparison against zero has no other possible side.
		count := byStatus[status]
		if count == 0 {
			continue
		}
		bar := strings.Repeat("░", dashBarWidth(count, largest, dashBarRoom))
		// min instead of comparing lengths: at exactly 14 the truncation does
		// nothing, so the comparison was another equivalent mutant.
		label := status[:min(len(status), dashStatusLabelWidth)]
		overviewLines = append(overviewLines, fmt.Sprintf("  %-14s %d  %s", label, count, bar))
	}

	overview := strings.Join(overviewLines, "\n")

	// Team workload
	assigneeTasks, assigneeActive := dashAssigneeCounts(m.tasks, selectedProject)

	// Stable order + row cap: the leftover height is discarded at the bottom.
	assignees := make([]string, 0, len(assigneeTasks))
	for assignee := range assigneeTasks {
		assignees = append(assignees, assignee)
	}
	sort.Strings(assignees)

	teamLines := []string{}
	teamLines = append(teamLines, "")
	teamLines = append(teamLines, styleColumnHeader.Render("Team Workload"))
	teamLines = append(teamLines, "")

	teamBudget := dashRowsAvailable(colLines, len(overviewLines), dashboardTeamHeader)
	for _, assignee := range assignees {
		if len(teamLines)-dashboardTeamHeader >= teamBudget {
			break
		}
		teamLines = append(teamLines, fmt.Sprintf("  %-14s %d tasks (%d active)", assignee, assigneeTasks[assignee], assigneeActive[assignee]))
	}

	team := strings.Join(teamLines, "\n")

	// Left column: Overview and Team Workload stacked. Its width comes out of
	// what it really needs, so the Active panel keeps the rest.
	leftBlock := lipgloss.JoinVertical(lipgloss.Left, overview, team)
	innerW := w - 2 // interior width for the content inside the border
	leftW, rightW := dashColumnWidthsFor(innerW, widestLine(leftBlock))

	// Active tasks panel
	activeLines := []string{}
	activeLines = append(activeLines, styleColumnHeader.Render("Active"))
	activeLines = append(activeLines, "")

	activeBudget := dashRowsAvailable(colLines, 0, dashboardActiveHeader)
	tasks := dashActiveTasks(m.tasks, selectedProject)
	shown := tasks[:min(len(tasks), activeBudget)]

	// The non-title columns are measured over the rows that are drawn, so a
	// short assignee gives its room to the title.
	assigneeW, projectW := dashRowColumns(shown, selectedProject == "")
	titleW := dashTitleWidth(shown, rightW, assigneeW, projectW)
	for _, t := range shown {
		activeLines = append(activeLines, dashActiveRow(t, titleW, assigneeW, projectW))
	}

	active := strings.Join(activeLines, "\n")

	// Truncate each column to its width before rendering it: if a line does
	// not fit, lipgloss would wrap it and the box would grow beyond the
	// calculated height, pushing the KeybindsBar off the screen.
	leftContent := truncateLines(leftBlock, leftW)
	rightContent := truncateLines(active, rightW)

	left := lipgloss.NewStyle().Width(leftW).Render(leftContent)
	right := lipgloss.NewStyle().Width(rightW).Render(rightContent)
	columns := lipgloss.JoinHorizontal(lipgloss.Top, left, right)

	content := lipgloss.JoinVertical(lipgloss.Left,
		projectsLine,
		sep,
		columns,
	)

	// Wrap with a rounded border
	borderFg := lipgloss.Color("8")
	return bordered.RenderWithTitleEx(
		lipgloss.RoundedBorder(),
		borderFg,
		bordered.AlignLeft,
		" Dashboard ",
		content,
		w,
	)
}

// renderProjectsLine draws the project list with the active tasks of each one
// and the selected project between brackets. It is the header shared by the
// Dashboard and the List: both show the same projects, the same counts and the
// same marker, so the selection reads the same in either view.
//
// selected is the name of the project to highlight. An empty name (no project
// selected, or the "all" filter) leaves every project unmarked instead of
// inventing a selection the view does not have.
func (m *Model) renderProjectsLine(selected string) string {
	label := "Projects: "
	if m.showArchived {
		label = "Archived: "
	}

	list := m.dashProjectList()
	if len(list) == 0 {
		return label + styleDim.Render("(none)")
	}

	parts := make([]string, 0, len(list)+1)
	for _, p := range list {
		parts = append(parts, projectChip(fmt.Sprintf("%s(%d)", p.Name, dashProjectTasks(m.tasks, p.Name)), p.Name == selected))
	}

	// The "All" entry comes after the last project and counts every active
	// task. It is selected when nothing narrower is, and the archived view has
	// none: its tasks are not the whole set.
	if !m.showArchived {
		chip := fmt.Sprintf("%s(%d)", dashAllName, dashProjectTasks(m.tasks, ""))
		parts = append(parts, projectChip(chip, projectsLineAllSelected(selected)))
	}

	return label + strings.Join(parts, "  ")
}

// dashSelectedProjectName returns the name of the project selected in the
// Dashboard, or "" when there is none.
func (m *Model) dashSelectedProjectName() string {
	if p := m.selectedDashProject(); p != nil {
		return p.Name
	}
	if dashAllSelected(m.dashProjectIdx, len(m.dashProjectList()), m.showArchived) {
		return dashAllName
	}
	return ""
}

// projectChip is one entry of the projects line: between brackets and bold
// when it is the selected one, plain otherwise. Both views draw it the same,
// so the selection reads the same in either.
func projectChip(text string, selected bool) string {
	if selected {
		return styleSelected.Render("[" + text + "]")
	}
	return text
}
