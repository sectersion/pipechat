package main

import (
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/ssh"
	"charm.land/wish/v2"
	"charm.land/wish/v2/bubbletea"
	"github.com/charmbracelet/colorprofile"
)

const (
	localTUI = false
	port     = "2222"

	// colors (from palette)
	background = "#313244"
	headerText = "#fab387"
	mainText   = "#cdd6f4"
	ourText    = "#94e2d5"
	theirText  = "#cba6f7"
	dimText    = "#6c7086"
)

type userMessage struct {
	text   string
	author string
}

type chatRoom struct {
	mu       sync.Mutex
	messages []userMessage
}

type model struct {
	room     *chatRoom
	messages []userMessage
	input    textinput.Model
	width    int
	height   int
	username string
	seen     int
}

var headerStyle = lipgloss.NewStyle().
	Bold(true).
	Foreground(lipgloss.Color(headerText)).
	Background(lipgloss.Color(background)).
	Padding(0, 1)

var allStyle = lipgloss.NewStyle().
	Background(lipgloss.Color(background))

var ourStyle = lipgloss.NewStyle().
	Background(lipgloss.Color(background)).
	Foreground(lipgloss.Color(ourText))

var theirStyle = lipgloss.NewStyle().
	Background(lipgloss.Color(background)).
	Foreground(lipgloss.Color(theirText))

func (r *chatRoom) Post(message userMessage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.messages = append(r.messages, message)
}

func (r *chatRoom) Since(n int) []userMessage {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n >= len(r.messages) {
		return nil
	}

	out := make([]userMessage, len(r.messages)-n)
	copy(out, r.messages[n:])
	return out
}

type tickMsg time.Time

func tick() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// postLocal adds a message to this session's view only. It never reaches the room.
func (m *model) postLocal(text string) {
	m.messages = append(m.messages, userMessage{text: text, author: ""})
}

func newModel(room *chatRoom, username string) model {
	ti := textinput.New()
	ti.Placeholder = "message the world"
	ti.Prompt = "> "
	ti.CharLimit = 500

	s := textinput.DefaultStyles(true)

	base := lipgloss.NewStyle().Background(lipgloss.Color(background))
	text := base.Foreground(lipgloss.Color(ourText))
	dim := base.Foreground(lipgloss.Color(dimText))

	s.Focused.Prompt = text
	s.Focused.Text = text
	s.Focused.Placeholder = dim

	s.Blurred.Prompt = text
	s.Blurred.Text = text
	s.Blurred.Placeholder = dim

	s.Cursor.Color = lipgloss.Color(ourText)

	ti.SetStyles(s)
	ti.Focus()

	return model{
		room:     room,
		username: username,
		input:    ti,
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(tick(), textinput.Blink)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit

		case "enter":
			text := strings.TrimSpace(m.input.Value())
			m.input.Reset()

			switch {
			case text == "":
				// nothing to send
			case text == "exit" || text == "quit":
				return m, tea.Quit
			case strings.HasPrefix(text, "/nick "):
				if newName := strings.TrimSpace(strings.TrimPrefix(text, "/nick ")); newName != "" {
					m.username = newName
				}
			case text == "/clear":
				m.messages = nil
			case text == "/shrug" || strings.HasPrefix(text, "/shrug "):
				arg := strings.TrimSpace(strings.TrimPrefix(text, "/shrug"))
				shrugged := strings.TrimSpace(arg + ` ¯\_(ツ)_/¯`)
				m.room.Post(userMessage{text: shrugged, author: m.username})
			case text == "/help":
				m.postLocal(strings.Join([]string{
					"Available commands:",
					"  /help                 show this message",
					"  /clear                clear your local messages",
					"  /shrug [text]         append a shrug to your message",
					"  /nick [nickname]      set your name without exiting",
				}, "\n"))
			default:

				log.Printf("[%s] %s", m.username, text)
				// The room is the source of truth; the next tick shows the message.
				m.room.Post(userMessage{text: text, author: m.username})
			}
			return m, nil
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case tickMsg:
		fresh := m.room.Since(m.seen)
		m.messages = append(m.messages, fresh...)
		m.seen += len(fresh)
		cmds = append(cmds, tick())
	}

	// Everything else (typing, cursor movement, paste, cursor blink) goes to the input.
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

// renderMessage wraps the message to the terminal width, so each
// returned line fits on screen and can be counted reliably.
func (m model) renderMessage(msg userMessage) string {
	style := theirStyle
	if msg.author == m.username {
		style = ourStyle
	}
	line := msg.text
	if msg.author != "" {
		line = msg.author + ": " + msg.text
	}
	// PaddingLeft matches the header's indent. Width includes padding in lipgloss.
	return style.Width(max(0, m.width)).PaddingLeft(1).Render(line)
}

func divider(width int) string {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(headerText)).
		Render(strings.Repeat("─", max(0, width)))
}

func (m model) View() tea.View {
	header := headerStyle.Width(max(0, m.width)).Render("pipechat - " + m.username)
	div := divider(m.width)

	// Fill the input row with the palette background, so it matches the rest of the screen.
	input := allStyle.Width(max(0, m.width)).Render(m.input.View())

	bodyHeight := max(0, m.height-lipgloss.Height(header)-lipgloss.Height(div)-lipgloss.Height(input))

	var lines []string
	for _, msg := range m.messages {
		lines = append(lines, strings.Split(m.renderMessage(msg), "\n")...)
	}
	if len(lines) > bodyHeight {
		lines = lines[len(lines)-bodyHeight:]
	}

	// Give the message area the same background so there are no gaps.
	messages := allStyle.
		Width(max(0, m.width)).
		Height(bodyHeight).
		AlignVertical(lipgloss.Bottom).
		Render(strings.Join(lines, "\n"))

	screen := lipgloss.JoinVertical(lipgloss.Left, header, messages, div, input)

	v := tea.NewView(allStyle.Width(max(0, m.width)).Height(max(0, m.height)).Render(screen))
	v.AltScreen = true
	return v
}

func main() {
	room := &chatRoom{}

	if localTUI {
		name := os.Getenv("USERNAME")
		if name == "" {
			name = os.Getenv("USER")
		}
		if name == "" {
			name = "local"
		}

		p := tea.NewProgram(newModel(room, name))
		if _, err := p.Run(); err != nil {
			log.Fatal(err)
		}
		return
	}

	s, err := wish.NewServer(
		wish.WithAddress(":"+port),
		// This directory must exist before the server starts.
		wish.WithHostKeyPath(".ssh/app_ed25519"),
		wish.WithMiddleware(
			bubbletea.MiddlewareWithProgramHandler(func(sess ssh.Session) *tea.Program {
				pty, _, _ := sess.Pty()
				log.Printf("term=%q", pty.Term)

				m := newModel(room, sess.User())

				opts := append(
					bubbletea.MakeOptions(sess),
					tea.WithColorProfile(colorprofile.ANSI256),
				)
				return tea.NewProgram(m, opts...)
			}),
		),
	)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("started pipechat server on port %s", port)
	log.Fatal(s.ListenAndServe())
}