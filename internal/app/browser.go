package app

import (
	"regexp"
	"sort"
	"strings"

	"github.com/AcidicSoil/gh-repo-manager/internal/github"
)

type sortField uint8

const (
	sortName sortField = iota
	sortUpdated
	sortVisibility
	sortArchived
	sortFork
	sortFieldCount
)

type sortDirection uint8

const (
	sortAscending sortDirection = iota
	sortDescending
)

func compareText(left, right string) int {
	if cmp := strings.Compare(strings.ToLower(left), strings.ToLower(right)); cmp != 0 {
		return cmp
	}
	return strings.Compare(left, right)
}
func compareBool(left, right bool) int {
	if left == right {
		return 0
	}
	if !left {
		return -1
	}
	return 1
}

func compareRepositoryPrimary(left, right github.Repository, field sortField) int {
	switch field {
	case sortUpdated:
		return strings.Compare(left.UpdatedAt, right.UpdatedAt)
	case sortVisibility:
		return compareBool(left.IsPrivate, right.IsPrivate)
	case sortArchived:
		return compareBool(left.IsArchived, right.IsArchived)
	case sortFork:
		return compareBool(left.IsFork, right.IsFork)
	default:
		return strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name))
	}
}

func compareRepositoryKey(left, right github.Repository) int {
	return compareText(repositoryKey(left), repositoryKey(right))
}

func compareRepository(left, right github.Repository, field sortField) int {
	if cmp := compareRepositoryPrimary(left, right, field); cmp != 0 {
		return cmp
	}
	return compareRepositoryKey(left, right)
}

func (m Model) transformedRepositories() []github.Repository {
	result := make([]github.Repository, 0, len(m.data.Repositories))
	var pattern *regexp.Regexp
	if m.regexMode && m.query != "" {
		pattern, _ = regexp.Compile(m.query)
	}
	plain := strings.ToLower(m.query)
	for _, repository := range m.data.Repositories {
		if repository.Owner != m.data.ActiveOwner {
			continue
		}
		if m.query != "" {
			haystack := repository.Owner + "/" + repository.Name + " " + repository.Description + " " + repository.URL
			if m.regexMode {
				if pattern == nil || !pattern.MatchString(haystack) {
					continue
				}
			} else if !strings.Contains(strings.ToLower(haystack), plain) {
				continue
			}
		}
		if m.visibility == visibilityPublic && repository.IsPrivate {
			continue
		}
		if m.visibility == visibilityPrivate && !repository.IsPrivate {
			continue
		}
		if m.archived == boolFalse && repository.IsArchived {
			continue
		}
		if m.archived == boolTrue && !repository.IsArchived {
			continue
		}
		if m.fork == boolFalse && repository.IsFork {
			continue
		}
		if m.fork == boolTrue && !repository.IsFork {
			continue
		}
		result = append(result, repository)
	}

	sort.Slice(result, func(i, j int) bool {
		primary := compareRepositoryPrimary(result[i], result[j], m.sortField)
		if primary != 0 {
			if m.sortDirection == sortDescending {
				primary = -primary
			}
			return primary < 0
		}
		return compareRepositoryKey(result[i], result[j]) < 0
	})
	return result
}

func (m *Model) mutateBrowserView(change func()) {
	before := m.transformedRepositories()
	oldIndex := m.cursor
	focusedKey := ""
	if oldIndex >= 0 && oldIndex < len(before) {
		focusedKey = repositoryKey(before[oldIndex])
	}
	change()
	after := m.transformedRepositories()
	if len(after) == 0 {
		m.cursor = 0
		return
	}
	if focusedKey != "" {
		for i, repository := range after {
			if repositoryKey(repository) == focusedKey {
				m.cursor = i
				return
			}
		}
	}
	if oldIndex < 0 {
		oldIndex = 0
	}
	if oldIndex >= len(after) {
		oldIndex = len(after) - 1
	}
	m.cursor = oldIndex
}

func (m *Model) moveTo(index int) {
	visible := m.transformedRepositories()
	if len(visible) == 0 {
		m.cursor = 0
		return
	}
	if index < 0 {
		index = 0
	}
	if index >= len(visible) {
		index = len(visible) - 1
	}
	m.cursor = index
}

func (m *Model) movePage(delta int) {
	capacity := m.layout().ListCapacity
	if capacity < 1 {
		capacity = 1
	}
	m.moveTo(m.cursor + delta*capacity)
}
