package docs_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestDocs_HeadingsAreConsistent(t *testing.T) {
	files, err := filepath.Glob("*.md")
	if err != nil {
		t.Fatalf("glob docs: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no Markdown files found in docs")
	}
	for _, file := range append(files, "../CLAUDE.md", "../README.md") {
		t.Run(filepath.Base(file), func(t *testing.T) {
			content, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("read %s: %v", file, err)
			}
			for _, problem := range headingProblems(string(content)) {
				t.Errorf("%s:%s", file, problem)
			}
		})
	}
}

func TestHeadingProblems(t *testing.T) {
	tests := map[string]struct {
		markdown string
		want     []string
	}{
		"consistent": {
			markdown: "# T\n## 1. A\n### 1.1 B\n#### 要件\n### 1.2 C\n## 2. D\n### 2.1 E",
		},
		"without numbers": {
			markdown: "# T\n## A\n### B\n## C",
		},
		"numbered subsection at the level of its section": {
			markdown: "# T\n## 1. A\n## 1.1 B",
			want:     []string{"3: 「1.1 B」は ### にする"},
		},
		"unnumbered heading at the level of a numbered one": {
			markdown: "# T\n## 1. A\n### 1.1 B\n### 要件",
			want:     []string{"4: 「要件」は番号付きの見出し「1.1 B」と同じかそれより上のレベルにある"},
		},
		"skipped section number": {
			markdown: "# T\n## 1. A\n## 3. B",
			want:     []string{"3: 「3. B」の番号は 2 にする"},
		},
		"skipped subsection number": {
			markdown: "# T\n## 1. A\n### 1.1 B\n### 1.3 C",
			want:     []string{"4: 「1.3 C」の番号は 1.2 にする"},
		},
		"subsection number of another section": {
			markdown: "# T\n## 1. A\n### 2.1 B",
			want:     []string{"3: 「2.1 B」の番号は 1.1 にする"},
		},
		"skipped level": {
			markdown: "# T\n## A\n#### B",
			want:     []string{"3: 「B」は見出しのレベルを飛ばしている"},
		},
		"headings in code blocks are ignored": {
			markdown: "# T\n## A\n```bash\n#### comment\n```\n### B",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := headingProblems(tt.markdown); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

var (
	headingPattern = regexp.MustCompile(`^(#{1,6}) +(.+)$`)
	numberPattern  = regexp.MustCompile(`^(?:(\d+)\.|(\d+\.\d+)) `)
)

// headingProblems returns the inconsistent headings of a Markdown document,
// each as "line: problem". "N." belongs at ## and "N.M" at ###.
func headingProblems(markdown string) []string {
	var problems []string
	var section, subsection, previousLevel, numberedLevel int
	var numberedTitle string
	inCode := false

	for i, line := range strings.Split(markdown, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inCode = !inCode
			continue
		}
		heading := headingPattern.FindStringSubmatch(line)
		if inCode || heading == nil {
			continue
		}
		level, title := len(heading[1]), heading[2]
		report := func(format string, args ...any) {
			problems = append(problems, fmt.Sprintf("%d: 「%s」", i+1, title)+fmt.Sprintf(format, args...))
		}

		if previousLevel > 0 && level > previousLevel+1 {
			report("は見出しのレベルを飛ばしている")
		}
		previousLevel = level

		number := numberPattern.FindStringSubmatch(title)
		if number == nil {
			if level <= numberedLevel {
				report("は番号付きの見出し「%s」と同じかそれより上のレベルにある", numberedTitle)
			}
			continue
		}

		got, want, wantLevel := number[1], "", 2
		if got != "" {
			section++
			subsection = 0
			want = fmt.Sprint(section)
		} else {
			subsection++
			got, want, wantLevel = number[2], fmt.Sprintf("%d.%d", section, subsection), 3
		}
		if got != want {
			report("の番号は %s にする", want)
		}
		if level != wantLevel {
			report("は %s にする", strings.Repeat("#", wantLevel))
		}
		numberedLevel, numberedTitle = level, title
	}
	return problems
}
