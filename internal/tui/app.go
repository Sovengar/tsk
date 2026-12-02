package tui

import (
	"fmt"
	"sort"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"tsk/internal/config"
	"tsk/internal/db"
	"tsk/internal/harness"
	"tsk/internal/model"
	"tsk/internal/state"
)

// Model is the TUI's main model.
type Model struct {
	width, height int

	database  *db.DB
	config    config.Config
	projects  []model.Project
	tasks     []model.Task
	filteredT []model.Task // cached filtered tasks

	currentView viewKind
	cursor      int
	pageSize    int // tasks per page in the List view

	// Filters
	filterProject  string
	filterStatus   string // "" = all; statusFilterAllActive = active; other = exact status
	filterAssignee string
	filterTag      string
	filterPriority int // -1 = all
	filterActive   bool
	filterText     string

	// Search by title/description (opened with "/")
	searchOpen   bool   // the prompt is being edited
	searchInput  string // live text while the prompt is open
	searchQuery  string // committed query applied to the listing
	searchBefore string // query committed before the prompt opened (esc restores it)

	// Kanban state
	kanbanCol int // column index in kanban
	kanbanRow int // row index within column

	// Gantt state
	offdays         []model.OffDay
	ganttCursor     int // row index in the gantt
	ganttOffsetDays int // horizontal scroll (days from the projection start)

	// Dashboard state
	dashProjectIdx    int // selected project index in dashboard
	showArchived      bool
	archivedProjects  []model.Project
	pendingSelectName string // project to select after reloading
	restoredProject   string // project loaded from persistent UI state

	// Project modal (create/edit project)
	projectModalOpen      bool
	projectModalEdit      bool
	projectModalField     int  // 0=name, 1=workflow, 2=list_order
	projectModalActive    bool // the field under the cursor is being edited
	projectNameInput      string
	projectWorkflowInput  string
	projectListOrderInput string
	projectEditingName    string // original name when editing

	// Confirmation (archive/restore project, delete off-day)
	confirmOpen    bool
	confirmAction  string // "archive" | "unarchive" | "delete-offday" | "delete-task"
	confirmProject string
	confirmOffday  model.OffDay
	confirmTaskID  int64

	// Status overlay (opened with "m" on a focused task)
	statusOpen        bool
	statusTaskID      int64
	statusList        []string
	statusIdx         int
	statusProjectID   int64 // 0 = keep the task's project; >0 = target when coming from "M"
	statusProjectName string

	// Priority overlay (opened with "p" on a focused task)
	priorityOpen   bool
	priorityTaskID int64
	priorityList   []int
	priorityIdx    int

	// Project picker for "M"
	moveProjectOpen   bool
	moveProjectIdx    int
	moveProjectTaskID int64
	moveProjectList   []model.Project

	// Assignee / off-day modal (opened with "m" from the Dashboard)
	assigneeModalOpen bool
	assigneeDetail    bool // false = people list, true = detail
	assigneeIdx       int
	assigneeOffdayIdx int

	// Off-day form
	offdayFormOpen   bool
	offdayFormField  int  // 0=start, 1=end, 2=note
	offdayFormActive bool // the field under the cursor is being edited
	offdayStartInput string
	offdayEndInput   string
	offdayNoteInput  string

	// Transient feedback toast
	toast     string
	toastKind string // "info" | "error"
	toastSeq  int

	// Detail modal
	detailOpen       bool
	detailTask       *model.Task
	detailComments   []model.Comment
	detailCommentSel int // -1 = none selected

	// Tag modal (opened with "t" from the Detail)
	tagOpen       bool
	tagInput      string
	tagSuggestIdx int // -1 = no suggestion selected

	// Task path modal (opened with "P" from the Detail)
	pathOpen   bool
	pathTaskID int64
	pathInput  string

	// Inline description editor (embedded in the detail's box)
	descEditOpen      bool
	descEditTaskID    int64
	descEditHadDetail bool // the detail was already open before editing
	descEditTextarea  textarea.Model

	// Help modal
	helpOpen bool

	// Filter modal
	filterOpen        bool
	filterFieldIdx    int    // 0=project, 1=status, 2=assignee, 3=priority, 4=tag
	filterFieldActive bool   // the field under the cursor is being edited
	filterSearch      string // fuzzy search of the active field
	filterOptionIdx   int    // option cursor of the active field

	// Ask AI picker (opened with "a" on a focused task)
	askAIOpen           bool
	askAIIndex          int
	askAIFocus          int // 0=harness, 1=model, 2=thinking
	askAIList           []harness.Harness
	askAITask           *model.Task
	askAIModel          string
	askAIThinking       string
	askAIModels         []string
	askAIModelIdx       int
	askAIThinkingLevels []string
	askAIThinkingIdx    int
	askAISearchOpen     bool
	askAISearch         string

	// New task modal
	newTaskOpen            bool
	newTaskFieldIdx        int  // 0=priority, 1=title, 2=description, 3=assignee, 4=tags
	newTaskFieldActive     bool // the field under the cursor is being edited
	newTaskPriority        int
	newTaskTitle           string
	newTaskAssignee        string
	newTaskAssigneeSuggIdx int // -1 = none selected
	newTaskTags            []string
	newTaskTagInput        string
	newTaskTagSuggIdx      int // -1 = none selected
	newTaskProject         string
	newTaskErr             string // inline validation (e.g. title required)
	newTaskTextarea        textarea.Model

	// KeybindsBar
	statusbar KeybindsBar

	// Preview of the selected task
	preview PreviewBar
}

// New builds the model with the database.
func New(database *db.DB, cfg config.Config) Model {
	pageSize := resolvePageSize(cfg.ListPageSize)
	saved := state.Load()
	return Model{
		database:         database,
		config:           cfg,
		currentView:      viewList,
		filterPriority:   -1,
		filterStatus:     statusFilterAllActive,
		pageSize:         pageSize,
		detailCommentSel: -1,
		tagSuggestIdx:    -1,
		width:            80,
		height:           24,
		statusbar:        NewKeybindsBar(80),
		preview:          NewPreviewBar(80),
		restoredProject:  saved.Project,
	}
}

// ---- Messages ----

type tasksLoadedMsg struct {
	tasks []model.Task
}

type projectsLoadedMsg struct {
	projects         []model.Project
	archivedProjects []model.Project
}

type offdaysLoadedMsg struct {
	offdays []model.OffDay
}

// taskCreateFailedMsg results from a failed task creation from the modal.
type taskCreateFailedMsg struct{ err error }

// askLaunchedMsg confirms a handoff was started (fire-and-forget).
type askLaunchedMsg struct{ name string }

// askFailedMsg carries a handoff spawn failure.
type askFailedMsg struct{ err error }

// offdaySavedMsg results from an off-day create or delete. err != nil indicates failure.
type offdaySavedMsg struct {
	err    error
	action string // "add" | "delete"
	name   string
}

// taskDeletedMsg results from hard-deleting a task from the TUI.
type taskDeletedMsg struct {
	id  int64
	err error
}

// tagToggledMsg results from toggling a tag: it brings the updated task (for
// the Detail) and the reloaded listing (for List/Kanban).
type tagToggledMsg struct {
	taskID int64
	task   *model.Task
	tasks  []model.Task
}

// ---- Commands ----

func (m *Model) loadProjects() tea.Cmd {
	return func() tea.Msg {
		projects, err := m.database.ListProjects()
		if err != nil {
			return projectsLoadedMsg{}
		}
		archived, err := m.database.ListArchivedProjects()
		if err != nil {
			archived = nil
		}
		return projectsLoadedMsg{projects: projects, archivedProjects: archived}
	}
}

func (m *Model) loadTasks() tea.Cmd {
	return func() tea.Msg {
		tasks, err := m.database.ListTasks("", "", "")
		if err != nil {
			return tasksLoadedMsg{}
		}
		return tasksLoadedMsg{tasks: tasks}
	}
}

// loadOffDays brings all the off-days for the Gantt's projection.
func (m *Model) loadOffDays() tea.Cmd {
	return func() tea.Msg {
		offdays, err := m.database.ListOffDays("")
		if err != nil {
			return offdaysLoadedMsg{}
		}
		return offdaysLoadedMsg{offdays: offdays}
	}
}

// taskActionCmd runs an action on a task and reloads the listing.
func (m Model) taskActionCmd(id int64, action func(int64) (*model.Task, error)) tea.Cmd {
	return func() tea.Msg {
		if _, err := action(id); err != nil {
			return nil
		}
		tasks, _ := m.database.ListTasks("", "", "")
		return tasksLoadedMsg{tasks: tasks}
	}
}

// toggleTagCmd adds the tag if the task does not have it, or removes it if it does.
// It reloads the listing so List/Kanban reflect the change.
func (m *Model) toggleTagCmd(taskID int64, tag string) tea.Cmd {
	return func() tea.Msg {
		t, err := m.database.GetTask(taskID)
		if err != nil {
			return nil
		}
		var updated *model.Task
		if model.HasTag(t.Tags, tag) {
			updated, err = m.database.RemoveTaskTags(taskID, []string{tag})
		} else {
			updated, err = m.database.AddTaskTags(taskID, []string{tag})
		}
		if err != nil {
			return nil
		}
		tasks, _ := m.database.ListTasks("", "", "")
		return tagToggledMsg{taskID: taskID, task: updated, tasks: tasks}
	}
}

// mergedWorkflow combines all projects' workflows into a single one.
func (m *Model) mergedWorkflow() []string {
	seen := make(map[string]bool)
	var result []string
	for _, p := range m.projects {
		for _, status := range p.Workflow {
			if !seen[status] {
				seen[status] = true
				result = append(result, status)
			}
		}
	}
	if len(result) == 0 {
		return model.DefaultWorkflow
	}
	return result
}

// kanbanWorkflow returns the Kanban's columns: the workflow of the project in
// context if one is selected, or the union of all of them in "all projects".
func (m *Model) kanbanWorkflow() []string {
	if m.filterProject != "" {
		if p := m.projectByName(m.filterProject); p != nil {
			return p.Workflow
		}
	}
	return m.mergedWorkflow()
}

// projectByName looks up an active project by name.
func (m *Model) projectByName(name string) *model.Project {
	for i := range m.projects {
		if m.projects[i].Name == name {
			return &m.projects[i]
		}
	}
	return nil
}

// commonWorkflow returns the statuses present in ALL projects, in the order
// of the first one. It is the valid set for filtering by status when no
// project is selected: a status that does not exist in all of them cannot
// filter tasks of all of them. With no projects it falls back to the default workflow.
func (m *Model) commonWorkflow() []string {
	if len(m.projects) == 0 {
		return model.DefaultWorkflow
	}
	var result []string
	for _, s := range m.projects[0].Workflow {
		common := true
		for _, p := range m.projects[1:] {
			if !model.HasStatus(p.Workflow, s) {
				common = false
				break
			}
		}
		if common {
			result = append(result, s)
		}
	}
	if len(result) == 0 {
		return model.DefaultWorkflow
	}
	return result
}

// taskMatchesFilter tells whether a task passes the active filters. The
// status is solved in a single place: statusFilterAllActive (default) leaves
// out the terminal ones, "" (all) does not restrict, and any other value
// demands an exact match. It is shared by List, Kanban and Gantt so that the
// filter header is consistent across all views.
func (m *Model) taskMatchesFilter(t model.Task) bool {
	return matchesStatus(m.filterStatus, t.Status, t.IsActive()) && m.taskMatchesOtherFilters(t)
}

// taskMatchesOtherFilters applies every filter except the status one. The
// Kanban status strip uses it to count the tasks a status really has even when
// the status filter is hiding that status: saying "(0, hidden)" for a status
// with cards was a lie.
func (m *Model) taskMatchesOtherFilters(t model.Task) bool {
	if m.filterProject != "" && t.ProjectName != m.filterProject {
		return false
	}
	if m.filterAssignee != "" && t.Assignee != m.filterAssignee {
		return false
	}
	if m.filterTag != "" && !model.HasTag(t.Tags, m.filterTag) {
		return false
	}
	if m.searchQuery != "" && !taskMatchesSearch(t, m.searchQuery) {
		return false
	}
	return matchesPriority(m.filterPriority, t.Priority)
}

// tasksInStatusIgnoringStatusFilter counts the tasks of a status applying
// every filter but the status one.
func (m *Model) tasksInStatusIgnoringStatusFilter(status string) int {
	n := 0
	for _, t := range m.tasks {
		if t.Status == status && m.taskMatchesOtherFilters(t) {
			n++
		}
	}
	return n
}

// filteredTasks returns the filtered tasks.
func (m *Model) filteredTasks() []model.Task {
	if m.filteredT != nil {
		return m.filteredT
	}

	var result []model.Task
	for _, t := range m.tasks {
		if m.taskMatchesFilter(t) {
			result = append(result, t)
		}
	}

	m.filteredT = result
	return result
}

func (m *Model) invalidateFilterCache() {
	m.filteredT = nil
	m.clampListCursor()
}

// listPageSize returns the effective page size of the List view.
func (m *Model) listPageSize() int {
	if m.pageSize <= 0 {
		return config.DefaultPageSize
	}
	return m.pageSize
}

// keybindsRows is the height of the keybinds bar for the current view and
// overlay. The List's page size needs it: the page has to fit under the bar
// and the bar's height changes with the view and with the open overlay.
func (m *Model) keybindsRows() int {
	m.statusbar.SetView(m.currentView)
	m.statusbar.SetOverlay(m.overlayKind())
	return lineCount(m.statusbar.View())
}

// listFitPageSize is the page the List really paints: the configured size, or
// fewer rows when the terminal cannot hold it whole together with the box
// chrome, the keybinds bar and one line of description.
//
// It is what makes "the whole page" true. The configured size alone promised
// ten rows and painted seven on a 24-row terminal, and the legend counted the
// ten. The floor at 1 keeps a page of one row instead of an empty box, and the
// minimum before the configured size is what makes the terminal win when it is
// the one that does not fit.
func (m *Model) listFitPageSize() int {
	room := m.height - m.keybindsRows() - listFixedRows - listProjectsRows - listPreviewMinRows
	return min(max(room, 1), m.listPageSize())
}

// listWindow is the List view's pagination solved in a single place.
//
// It existed because the calculation was spread: the page was derived from the
// cursor multiplied by the size, and five callers repeated that arithmetic,
// each with its own edge. Spread out, each copy is a place where a mutant can
// hang the loop (a `cursor++` inside an inverted `if` never terminates) or die
// without any test noticing. Here there is no manual advancement at all:
// everything comes out of min/max over integers, and every consumer reads the same window.
type listWindow struct {
	total int // tasks after filtering
	size  int // rows per page
	page  int // current page, base 0
	pages int // total pages, always >= 1
	start int // first visible index
	end   int // index right after the last visible
}

func (m *Model) listWindow() listWindow {
	size := m.listFitPageSize()
	total := len(m.filteredTasks())
	pages := max(1, (total+size-1)/size)
	// The page is bounded to [0, pages-1]. Before it was not bounded and an
	// out-of-range cursor gave an empty window with a caption like "Page 20/2";
	// it is unreachable from the UI because clampListCursor runs first, but a
	// view that preserves itself should not depend on that order.
	page := min(max(m.cursor/size, 0), pages-1)
	start := page * size
	return listWindow{
		total: total,
		size:  size,
		page:  page,
		pages: pages,
		start: start,
		end:   min(start+size, total),
	}
}

// clampCursor puts a cursor inside the visible window. With an empty list
// the cursor is 0; otherwise it is bounded to the shown range. It is
// expressed with min/max instead of a chain of if: the chain has branches
// that only tell themselves apart if the test reaches each one, and its
// negated version leaves a cursor at -1 that the rest of the view does not recover from.
func (w listWindow) clampCursor(cursor int) int {
	if w.total == 0 {
		return 0
	}
	return min(max(cursor, w.start), w.end-1)
}

// nextPageStart returns the cursor to the first element of the next page, and
// false if the current one is the last.
func (w listWindow) nextPageStart() (int, bool) {
	if w.page >= w.pages-1 {
		return 0, false
	}
	return w.start + w.size, true
}

// prevPageStart returns the cursor to the first element of the previous page,
// and false if it is already on the first.
func (w listWindow) prevPageStart() (int, bool) {
	if w.page == 0 {
		return 0, false
	}
	return w.start - w.size, true
}

// pageBounds returns the range [start, end) of tasks that make up the current
// page. It is the only access left to the window: totalPages and currentPage
// disappeared because each caller repeated its own arithmetic and both things
// now come out of listWindow.
func (m *Model) pageBounds() (int, int) {
	w := m.listWindow()
	return w.start, w.end
}

// pageLegend describes the page's range: "1-10 of 306 · Page 1/31".
func (m *Model) pageLegend() string {
	w := m.listWindow()
	first := 0
	if w.total > 0 {
		first = w.start + 1
	}
	return fmt.Sprintf("%d-%d of %d · Page %d/%d",
		first, w.end, w.total, w.page+1, w.pages)
}

// clampListCursor keeps the cursor inside the filtered tasks.
func (m *Model) clampListCursor() {
	m.cursor = m.listWindow().clampCursor(m.cursor)
}

// ---- Init / Update / View ----

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.loadProjects(), m.loadTasks())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.statusbar.SetWidth(msg.Width)
		m.preview.SetWidth(msg.Width)
		if m.descEditOpen {
			m.resizeDescEditor()
		}
		if m.newTaskOpen {
			m.newTaskTextarea.SetWidth(m.newTaskTextareaWidth())
		}
		return m, nil

	case projectsLoadedMsg:
		m.projects = msg.projects
		m.archivedProjects = msg.archivedProjects
		if m.restoredProject != "" {
			if m.projectByName(m.restoredProject) != nil {
				m.filterProject = m.restoredProject
				m.invalidateFilterCache()
			}
			m.restoredProject = ""
		}
		if m.pendingSelectName != "" {
			m.selectProjectByName(m.pendingSelectName)
			m.pendingSelectName = ""
		}
		m.clampDashProjectIdx()
		return m, nil

	case projectSavedMsg:
		return m.handleProjectSaved(msg)

	case toastExpiredMsg:
		if msg.seq == m.toastSeq {
			m.toast = ""
			m.toastKind = ""
		}
		return m, nil

	case tasksLoadedMsg:
		m.tasks = msg.tasks
		m.invalidateFilterCache()
		return m, nil

	case tagToggledMsg:
		if msg.task != nil {
			m.tasks = msg.tasks
			m.invalidateFilterCache()
			if m.detailTask != nil && m.detailTask.ID == msg.taskID {
				m.detailTask = msg.task
			}
		}
		return m, nil

	case pathSavedMsg:
		if msg.err != nil {
			return m, m.setToast(msg.err.Error(), "error")
		}
		m.tasks = msg.tasks
		m.invalidateFilterCache()
		if m.detailTask != nil && m.detailTask.ID == msg.taskID {
			m.detailTask = msg.task
		}
		return m, nil

	case offdaysLoadedMsg:
		m.offdays = msg.offdays
		return m, nil

	case offdaySavedMsg:
		return m.handleOffdaySaved(msg)

	case taskDeletedMsg:
		if msg.err != nil {
			return m, m.setToast(msg.err.Error(), "error")
		}
		m.detailOpen = false
		m.detailTask = nil
		m.detailComments = nil
		m.detailCommentSel = -1
		return m, tea.Batch(m.setToast("task deleted", "info"), m.loadTasks())

	case editorFinishedMsg:
		if msg.err != nil {
			return m, nil
		}
		if msg.file != "" {
			return m, m.updateTaskFromEdit(msg.taskID, msg.file)
		}
		return m, nil

	case taskCreateFailedMsg:
		if msg.err != nil {
			return m, m.setToast(msg.err.Error(), "error")
		}
		return m, nil

	case askLaunchedMsg:
		return m, m.setToast("Handoff launched to "+msg.name, "info")

	case askFailedMsg:
		return m, m.setToast(msg.err.Error(), "error")

	case commentsLoadedMsg:
		if m.detailOpen && m.detailTask != nil && m.detailTask.ID == msg.taskID {
			m.detailComments = msg.comments
			m.detailCommentSel = msg.selectIdx
		}
		return m, nil

	case commentFinishedMsg:
		if msg.err != nil || msg.body == "" {
			return m, nil
		}
		return m, m.addCommentCmd(msg.taskID, msg.body)

	case commentUpdatedMsg:
		// The body is already in the DB: it is enough to patch the row on
		// screen, and only when the detail still shows the task it belongs to.
		if m.detailOpen && m.detailTask != nil && m.detailTask.ID == msg.taskID && inRange(msg.sel, len(m.detailComments)) {
			m.detailComments[msg.sel].Body = msg.body
		}
		return m, nil

	case commentEditedMsg:
		// An editor that leaves the file empty keeps the old body: the update
		// would be refused and the person would lose the text by accident.
		if msg.err != nil || msg.body == "" {
			return m, nil
		}
		return m, m.updateCommentCmd(msg.taskID, msg.commentID, msg.body, msg.sel)

	case tea.PasteMsg:
		// The inline editor's and the task form's textareas handle the paste.
		if m.descEditOpen {
			return m.handleDescEditKey(msg)
		}
		if m.newTaskOpen {
			return m.handleNewTaskPaste(msg)
		}
		if m.tagOpen {
			return m.handleTagPaste(msg.Content)
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	default:
		// The inline editor's textarea emits private package messages
		// (pasteMsg/copyMsg) as a result of its async commands. They are
		// neither tea.KeyMsg nor tea.PasteMsg, so they have to be forwarded to its Update.
		if m.descEditOpen {
			return m.handleDescEditKey(msg)
		}
		if goesToNewTaskTextarea(m.newTaskOpen, m.newTaskFieldActive, m.newTaskFieldIdx) {
			var cmd tea.Cmd
			m.newTaskTextarea, cmd = m.newTaskTextarea.Update(msg)
			return m, cmd
		}
	}

	return m, nil
}

// goesToNewTaskTextarea says whether a message that is neither key nor paste
// has to be forwarded to the form's description textarea.
//
// The decision was written inside Update's default, and there it could not
// be checked: the messages arriving through that branch are private to the
// textarea package (pasteMsg, copyMsg), which are not exported, so a test
// cannot build one and see where it ends up. With the condition extracted to
// a pure function, the routing can be checked whole: which combinations go
// to the textarea and which do not, without needing the message that triggers it.
//
// Note on the edge: the description field is the ONLY one carrying an
// embedded textarea, because it is the only multiline one. The other fields
// are one-line and are typed by hand.
func goesToNewTaskTextarea(newTaskOpen, fieldActive bool, fieldIdx int) bool {
	return newTaskOpen && fieldActive && fieldIdx == newTaskFieldDescription
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// Destructive action confirmation (strict overlay)
	if m.confirmOpen {
		return m.handleConfirmKey(key)
	}

	// Status overlay and move-to-project picker (strict overlays)
	if m.statusOpen {
		return m.handleStatusKey(key)
	}
	if m.priorityOpen {
		return m.handlePriorityKey(key)
	}
	if m.moveProjectOpen {
		return m.handleMoveProjectKey(key)
	}

	// Project modal takes priority
	if m.projectModalOpen {
		return m.handleProjectModalKey(key)
	}

	// New task modal takes priority
	if m.newTaskOpen {
		return m.handleNewTaskKey(msg)
	}

	// Inline description editor (can overlay the detail)
	if m.descEditOpen {
		return m.handleDescEditKey(msg)
	}

	// Tag modal (overlays the detail)
	if m.tagOpen {
		return m.handleTagModalKey(key)
	}

	// Task path modal (overlays the detail)
	if m.pathOpen {
		return m.handlePathKey(key)
	}

	// Ask AI picker (overlays the detail)
	if m.askAIOpen {
		return m.handleAskAIKey(key)
	}

	// Detail modal keys
	if m.detailOpen {
		return m.handleDetailKey(key)
	}

	// Filter modal keys
	if m.filterOpen {
		return m.handleFilterModalKey(key)
	}

	// Search prompt (opened with "/")
	if m.searchOpen {
		return m.handleSearchKey(msg)
	}

	// Assignee / off-day modal (form above the list)
	if m.offdayFormOpen {
		return m.handleOffdayFormKey(key)
	}
	if m.assigneeModalOpen {
		return m.handleAssigneeModalKey(key)
	}

	// Global keys
	if newM, cmd, handled := handleGlobalKeys(&m, msg); handled {
		return newM, cmd
	}

	// View-specific keys
	switch m.currentView {
	case viewDashboard:
		return m.handleDashboardKey(key)
	case viewList:
		return m.handleListKey(key)
	case viewKanban:
		return m.handleKanbanKey(key)
	case viewGantt:
		return m.handleGanttKey(key)
	}

	return m, nil
}

func (m Model) handleDashboardKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "tab", "j", "down":
		// Cycle through visible projects and the "All" entry
		m.dashProjectIdx = cycleIndex(m.dashProjectIdx, dashSelectionSize(len(m.dashProjectList()), m.showArchived), 1)
	case "shift+tab", "k", "up":
		m.dashProjectIdx = cycleIndex(m.dashProjectIdx, dashSelectionSize(len(m.dashProjectList()), m.showArchived), -1)
	case "i":
		// New project: the Dashboard holds the global config
		return m, m.openProjectModal(false)
	case "e":
		if p := m.selectedDashProject(); p != nil {
			return m, m.openProjectModalForEdit(p)
		}
	case "d":
		if p := m.selectedDashProject(); p != nil && !m.showArchived {
			m.confirmOpen = true
			m.confirmAction = "archive"
			m.confirmProject = p.Name
		}
	case "r":
		if p := m.selectedDashProject(); p != nil && m.showArchived {
			m.confirmOpen = true
			m.confirmAction = "unarchive"
			m.confirmProject = p.Name
		}
	case "A":
		m.showArchived = !m.showArchived
		m.dashProjectIdx = 0
	case "m":
		// Manage off-days per person.
		m.openAssigneeModal()
		return m, m.loadOffDays()
	}
	return m, nil
}

func (m Model) handleListKey(key string) (tea.Model, tea.Cmd) {
	m.clampListCursor()
	tasks := m.filteredTasks()

	switch key {
	case "tab":
		// Switch project by cycling the Project filter, as in the Dashboard.
		m.cycleProjectFilter(1)
		m.cursor = 0
		return m, nil
	case "shift+tab":
		// Same cycle, backwards.
		m.cycleProjectFilter(-1)
		m.cursor = 0
		return m, nil
	case "j", "down":
		// Go down to the end of the page; it bounds instead of incrementing
		// inside an if, which is the shape that hangs when the increment is inverted.
		w := m.listWindow()
		m.cursor = w.clampCursor(m.cursor + 1)
	case "k", "up":
		w := m.listWindow()
		m.cursor = w.clampCursor(m.cursor - 1)
	case "n":
		// Next page: jump to the first element of the next page.
		if next, ok := m.listWindow().nextPageStart(); ok {
			m.cursor = next
		}
	case "p":
		// Previous page: jump to the first element of the previous page.
		if prev, ok := m.listWindow().prevPageStart(); ok {
			m.cursor = prev
		}
	case "N":
		// Go to the last page: cursor to the last element.
		if w := m.listWindow(); w.total > 0 {
			m.cursor = w.total - 1
		}
	case "P":
		// Go to the first page: cursor to the first element.
		m.cursor = 0
	case "i":
		// New task
		return m, m.newTask()
	case "a":
		// Ask AI: hand the focused task off to a harness.
		return m, m.openAskAI(m.selectedTask())
	case "enter":
		if inRange(m.cursor, len(tasks)) {
			t := tasks[m.cursor]
			m.detailOpen = true
			m.detailTask = &t
			m.detailComments = nil
			m.detailCommentSel = -1
			return m, m.loadCommentsCmd(t.ID)
		}
	case "m":
		// Status overlay: the next workflow status first.
		if inRange(m.cursor, len(tasks)) {
			t := tasks[m.cursor]
			return m, m.openStatus(&t)
		}
	case "M":
		// Move the task to another project, then pick its status there.
		if inRange(m.cursor, len(tasks)) {
			t := tasks[m.cursor]
			return m, m.openMoveProject(&t)
		}
	case "f":
		// Open filter modal
		return m, m.openFilterModal()
	case "/":
		// Open the search prompt by title/description
		return m, m.openSearch()
	case "ctrl+p":
		if inRange(m.cursor, len(tasks)) {
			t := tasks[m.cursor]
			next := nextPriority(t.Status, t.Priority)
			return m, m.taskActionCmd(t.ID, func(id int64) (*model.Task, error) {
				return m.database.UpdateTask(id, map[string]any{"priority": next})
			})
		}
	}

	return m, nil
}

func (m Model) handleKanbanKey(key string) (tea.Model, tea.Cmd) {
	m.clampKanbanCursor()

	// Open the filters before the empty-columns cut, so that it works even if
	// the board has nothing.
	if key == "f" {
		return m, m.openFilterModal()
	}
	if key == "/" {
		return m, m.openSearch()
	}

	// Tab changes project by cycling the Project filter (like the Dashboard).
	// The columns are navigated with h/l or ←/→, which already did the same.
	if key == "tab" {
		m.cycleProjectFilter(1)
		m.clampKanbanCursor()
		return m, nil
	}
	if key == "shift+tab" {
		m.cycleProjectFilter(-1)
		m.clampKanbanCursor()
		return m, nil
	}

	cols := m.kanbanColumns()
	if len(cols) == 0 {
		return m, nil
	}
	colTasks := cols[m.kanbanCol].tasks

	switch key {
	case "h", "left":
		// Changing column resets the row: the row index is per column, so
		// leaving it pointing where it no longer is would be a "selectedTask"
		// of another column.
		if prev := shiftIndex(m.kanbanCol, len(cols), -1); prev != m.kanbanCol {
			m.kanbanCol = prev
			m.kanbanRow = 0
		}
	case "l", "right":
		if next := shiftIndex(m.kanbanCol, len(cols), 1); next != m.kanbanCol {
			m.kanbanCol = next
			m.kanbanRow = 0
		}
	case "j", "down":
		m.kanbanRow = cycleIndex(m.kanbanRow, len(colTasks), 1)
	case "k", "up":
		m.kanbanRow = cycleIndex(m.kanbanRow, len(colTasks), -1)
	case "m":
		// Status overlay: the next workflow status first.
		if inRange(m.kanbanRow, len(colTasks)) {
			t := colTasks[m.kanbanRow]
			return m, m.openStatus(&t)
		}
	case "M":
		// Move the card to another project, then pick its status there.
		if inRange(m.kanbanRow, len(colTasks)) {
			t := colTasks[m.kanbanRow]
			return m, m.openMoveProject(&t)
		}
	case "i":
		// New task
		return m, m.newTask()
	case "a":
		// Ask AI: hand the focused task off to a harness.
		return m, m.openAskAI(m.selectedTask())
	case "enter":
		if inRange(m.kanbanRow, len(colTasks)) {
			t := colTasks[m.kanbanRow]
			m.detailOpen = true
			m.detailTask = &t
			m.detailComments = nil
			m.detailCommentSel = -1
			return m, m.loadCommentsCmd(t.ID)
		}
	case "ctrl+p":
		if inRange(m.kanbanRow, len(colTasks)) {
			t := colTasks[m.kanbanRow]
			next := nextPriority(t.Status, t.Priority)
			return m, m.taskActionCmd(t.ID, func(id int64) (*model.Task, error) {
				return m.database.UpdateTask(id, map[string]any{"priority": next})
			})
		}
	}

	return m, nil
}

func (m Model) tasksInColumn(status string) []model.Task {
	var result []model.Task
	for _, t := range m.tasks {
		if t.Status != status {
			continue
		}
		if !m.taskMatchesFilter(t) {
			continue
		}
		result = append(result, t)
	}
	return result
}

func (m Model) handleDetailKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		// First deselect the comment; if there is none, close the modal.
		if m.detailCommentSel >= 0 {
			m.detailCommentSel = -1
			return m, nil
		}
		m.detailOpen = false
		m.detailTask = nil
		m.detailComments = nil
		return m, nil
	case "j", "down":
		if len(m.detailComments) == 0 {
			return m, nil
		}
		m.detailCommentSel = nextCommentSel(m.detailCommentSel, len(m.detailComments))
		return m, nil
	case "k", "up":
		m.detailCommentSel = prevCommentSel(m.detailCommentSel)
		return m, nil
	case "c":
		// New comment in the external editor.
		if m.detailTask != nil {
			editorCmd := editorCommand(m.config.Editor.Command)
			return m, commentCmd(m.detailTask.ID, editorCmd)
		}
	case "t":
		// Open the opened task's tag modal.
		if m.detailTask != nil {
			m.tagOpen = true
			m.tagInput = ""
			m.tagSuggestIdx = -1
		}
	case "a":
		// Ask AI: hand the opened task off to a harness.
		return m, m.openAskAI(m.detailTask)
	case "e":
		// With a comment selected, e edits that comment in the external editor:
		// its one-line row truncates the body, so the editor is the only place
		// where a long comment can be read. Without a selection it edits the
		// description inline, as before.
		if m.detailTask == nil {
			return m, nil
		}
		if inRange(m.detailCommentSel, len(m.detailComments)) {
			editorCmd := editorCommand(m.config.Editor.Command)
			return m, editCommentCmd(m.detailComments[m.detailCommentSel], editorCmd, m.detailCommentSel)
		}
		return m, m.openDescEditor()
	case "E":
		// Full external editor (write in nvim).
		if m.detailTask != nil {
			editorCmd := editorCommand(m.config.Editor.Command)
			cmd := editTaskCmd(*m.detailTask, editorCmd)
			m.detailOpen = false
			m.detailTask = nil
			return m, cmd
		}
	case "m":
		// Status overlay; the detail stays open behind it until Enter.
		if m.detailTask != nil {
			return m, m.openStatus(m.detailTask)
		}
	case "p":
		// Priority overlay; the detail stays open behind it until Enter.
		if m.detailTask != nil {
			return m, m.openPriority(m.detailTask)
		}
	case "P":
		// Per-task working directory; empty inherits the project path.
		if m.detailTask != nil {
			return m, m.openPath(m.detailTask)
		}
	case "M":
		// Move to another project, then pick its status there.
		if m.detailTask != nil {
			return m, m.openMoveProject(m.detailTask)
		}
	case "d":
		// Delete the selected comment; with none selected it does nothing.
		if m.detailTask == nil {
			return m, nil
		}
		if inRange(m.detailCommentSel, len(m.detailComments)) {
			comment := m.detailComments[m.detailCommentSel]
			return m, m.deleteCommentCmd(m.detailTask.ID, comment.ID, m.detailCommentSel)
		}
	case "D", "delete":
		// Hard-delete the opened task (with confirmation).
		if m.detailTask == nil {
			return m, nil
		}
		m.confirmOpen = true
		m.confirmAction = "delete-task"
		m.confirmTaskID = m.detailTask.ID
		m.confirmProject = m.detailTask.Title
	case "q":
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) uniqueAssignees() []string {
	seen := make(map[string]bool)
	result := []string{"Me"} // always present, it is the user
	seen["Me"] = true
	for _, t := range m.tasks {
		if !seen[t.Assignee] && t.Assignee != "" {
			seen[t.Assignee] = true
			result = append(result, t.Assignee)
		}
	}
	return result
}

// uniqueTags returns the tags in use across all tasks, without repeats and
// sorted alphabetically. It is the option source of the tag filter.
func (m Model) uniqueTags() []string {
	return m.tagsForProject("")
}

// tagsForProject returns the tags in use in a project, without repeats and
// sorted alphabetically. The empty project means "all projects", the union.
func (m Model) tagsForProject(project string) []string {
	seen := make(map[string]bool)
	var result []string
	for _, t := range m.tasks {
		if project != "" && t.ProjectName != project {
			continue
		}
		for _, tag := range t.Tags {
			if !seen[tag] {
				seen[tag] = true
				result = append(result, tag)
			}
		}
	}
	sort.Strings(result)
	return result
}

// selectedTask returns the task selected in the current view, or nil if there is none.
func (m *Model) selectedTask() *model.Task {
	switch m.currentView {
	case viewList:
		tasks := m.filteredTasks()
		if inRange(m.cursor, len(tasks)) {
			return &tasks[m.cursor]
		}
	case viewKanban:
		cols := m.kanbanColumns()
		if !inRange(m.kanbanCol, len(cols)) {
			break
		}
		tasks := cols[m.kanbanCol].tasks
		if inRange(m.kanbanRow, len(tasks)) {
			return &tasks[m.kanbanRow]
		}
	case viewGantt:
		rows := m.ganttRows()
		if rowIsTask(rows, m.ganttCursor) {
			return &rows[m.ganttCursor].entry.Task
		}
	}
	return nil
}

// previewBudget calculates how many description lines the preview can show
// without pushing the content nor the keybinds off the screen.
//
// In the List the page comes first: the preview takes what the whole page
// leaves, so the number of task rows painted does not change with the length
// of the description. The other views have no paginated page to protect and
// keep the shared split.
func (m Model) previewBudget(keybindsHeight, toastLines int) int {
	if m.currentView == viewList && !m.detailOpen && !m.descEditOpen {
		return listPreviewBudgetFor(m.height, keybindsHeight, toastLines, m.listFitPageSize())
	}
	return previewBudgetFor(m.height, keybindsHeight)
}

// overlayKind returns the active modal, in the same priority order as
// handleKey: confirmation, project, new task, description editor, tags,
// detail, filters.
func (m Model) overlayKind() overlayKind {
	switch {
	case m.confirmOpen:
		return overlayConfirm
	case m.statusOpen:
		return overlayStatus
	case m.moveProjectOpen:
		return overlayMoveProject
	case m.projectModalOpen:
		return overlayProject
	case m.newTaskOpen:
		return overlayNewTask
	case m.descEditOpen:
		return overlayDescEdit
	case m.tagOpen:
		return overlayTag
	case m.pathOpen:
		return overlayPath
	case m.askAIOpen:
		return overlayAskAI
	case m.detailOpen:
		return overlayDetail
	case m.filterOpen:
		return overlayFilter
	case m.offdayFormOpen:
		return overlayOffdayForm
	case m.assigneeModalOpen && m.assigneeDetail:
		return overlayAssigneeDetail
	case m.assigneeModalOpen:
		return overlayAssignee
	}
	return overlayNone
}

func (m Model) View() tea.View {
	// KeybindsBar always at the bottom.
	m.statusbar.SetView(m.currentView)
	m.statusbar.SetOverlay(m.overlayKind())
	keybinds := m.statusbar.View()
	keybindsHeight := lineCount(keybinds)

	// Feedback toast: it takes one line above the preview, so it is measured
	// first: the List discounts it before giving the description its room.
	toastView := m.renderToast()
	toastLines := lineCount(toastView)

	// The preview adjusts to the leftover height so as not to push the keybinds.
	m.preview.SetTask(m.selectedTask())
	m.preview.SetMaxLines(m.previewBudget(keybindsHeight, toastLines))
	preview := m.preview.View()

	// The detail and the inline editor already show the description: no preview.
	if m.detailOpen || m.descEditOpen {
		preview = ""
	}

	budget := contentBudget(m.height, lineCount(preview)+toastLines, keybindsHeight)

	var content string
	switch m.currentView {
	case viewDashboard:
		content = m.renderDashboard(budget)
	case viewKanban:
		content = m.renderKanban(budget)
	case viewGantt:
		content = m.renderGantt(budget)
	case viewList:
		content = m.renderList(budget)
	default:
		content = m.renderDashboard(budget)
	}

	if m.detailOpen && m.detailTask != nil {
		content = m.renderDetail(m.detailTask, budget)
	}

	if m.tagOpen {
		content = m.renderTagModal(content)
	}

	if m.pathOpen {
		content = m.renderPathModal(content)
	}

	if m.askAIOpen {
		content = m.renderAskAIModal(content)
	}

	if m.filterOpen {
		content = m.renderFilterModal(content)
	}

	if m.newTaskOpen {
		content = m.renderNewTaskModal(content)
	}

	if m.projectModalOpen {
		content = m.renderProjectModal(content)
	}

	if m.assigneeModalOpen {
		content = m.renderAssigneeModal(content)
	}

	if m.offdayFormOpen {
		content = m.renderOffdayForm(content)
	}

	if m.confirmOpen {
		content = m.renderConfirmModal(content)
	}

	if m.moveProjectOpen {
		content = m.renderMoveProjectModal(content)
	}

	if m.statusOpen {
		content = m.renderStatusModal(content)
	}
	if m.priorityOpen {
		content = m.renderPriorityModal(content)
	}

	if m.helpOpen {
		content = m.renderHelpModal(content)
	}

	v := tea.NewView(joinSections(content, toastView, preview, keybinds))
	v.AltScreen = true
	return v
}
