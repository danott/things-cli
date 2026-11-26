//go:build integration

package things

import (
	"encoding/json"
	"fmt"
)

// JXA readers: ground truth for the SQLite reads in the integration tests.
// The CLI never reads through JXA.

// ListProjectTodos returns todos belonging to a project.
func ListProjectTodos(projectName string) ([]Todo, error) {
	script := fmt.Sprintf(projectTodosScript, escapeJS(projectName), escapeJS(projectName))
	raw, err := RunJXA(script)
	if err != nil {
		return nil, fmt.Errorf("list project todos: %w", err)
	}
	var todos []Todo
	if err := json.Unmarshal(raw, &todos); err != nil {
		return nil, fmt.Errorf("parse todos: %w", err)
	}
	return todos, nil
}

// ListAreaTodos returns todos belonging to an area.
func ListAreaTodos(areaName string) ([]Todo, error) {
	script := fmt.Sprintf(areaTodosScript, escapeJS(areaName), escapeJS(areaName))
	raw, err := RunJXA(script)
	if err != nil {
		return nil, fmt.Errorf("list area todos: %w", err)
	}
	var todos []Todo
	if err := json.Unmarshal(raw, &todos); err != nil {
		return nil, fmt.Errorf("parse todos: %w", err)
	}
	return todos, nil
}

// ListTagTodos returns todos with a specific tag.
func ListTagTodos(tagName string) ([]Todo, error) {
	script := fmt.Sprintf(tagTodosScript, escapeJS(tagName))
	raw, err := RunJXA(script)
	if err != nil {
		return nil, fmt.Errorf("list tag todos: %w", err)
	}
	var todos []Todo
	if err := json.Unmarshal(raw, &todos); err != nil {
		return nil, fmt.Errorf("parse todos: %w", err)
	}
	return todos, nil
}

// GetTodo returns a single todo by ID.
func GetTodo(id string) (*Todo, error) {
	script := fmt.Sprintf(getTodoScript, escapeJS(id))
	raw, err := RunJXA(script)
	if err != nil {
		return nil, fmt.Errorf("get todo %q: %w", id, err)
	}
	var todo Todo
	if err := json.Unmarshal(raw, &todo); err != nil {
		return nil, fmt.Errorf("parse todo: %w", err)
	}
	return &todo, nil
}

// GetProject returns a single project by ID.
func GetProject(id string) (*Project, error) {
	script := fmt.Sprintf(getProjectScript, escapeJS(id))
	raw, err := RunJXA(script)
	if err != nil {
		return nil, fmt.Errorf("get project %q: %w", id, err)
	}
	var project Project
	if err := json.Unmarshal(raw, &project); err != nil {
		return nil, fmt.Errorf("parse project: %w", err)
	}
	return &project, nil
}

const projectTodosScript = `
const things = Application("Things3");
const project = things.projects.byName("%s");
const todos = project.toDos();
JSON.stringify(todos.map(t => ({
  id: t.id(),
  name: t.name(),
  status: t.status(),
  notes: t.notes() || "",
  tagNames: t.tagNames() || "",
  dueDate: t.dueDate() ? t.dueDate().toISOString() : null,
  activationDate: t.activationDate() ? t.activationDate().toISOString() : null,
  creationDate: t.creationDate() ? t.creationDate().toISOString() : null,
  modificationDate: t.modificationDate() ? t.modificationDate().toISOString() : null,
  completionDate: t.completionDate() ? t.completionDate().toISOString() : null,
  cancellationDate: t.cancellationDate() ? t.cancellationDate().toISOString() : null,
  projectName: "%s",
  areaName: ""
})));
`

const areaTodosScript = `
const things = Application("Things3");
const area = things.areas.byName("%s");
const todos = area.toDos();
JSON.stringify(todos.map(t => {
  const proj = t.project();
  return {
    id: t.id(),
    name: t.name(),
    status: t.status(),
    notes: t.notes() || "",
    tagNames: t.tagNames() || "",
    dueDate: t.dueDate() ? t.dueDate().toISOString() : null,
    activationDate: t.activationDate() ? t.activationDate().toISOString() : null,
    creationDate: t.creationDate() ? t.creationDate().toISOString() : null,
    modificationDate: t.modificationDate() ? t.modificationDate().toISOString() : null,
    completionDate: t.completionDate() ? t.completionDate().toISOString() : null,
    cancellationDate: t.cancellationDate() ? t.cancellationDate().toISOString() : null,
    projectName: proj ? proj.name() : "",
    areaName: "%s"
  };
}));
`

const tagTodosScript = `
const things = Application("Things3");
const tag = things.tags.byName("%s");
const todos = tag.toDos();
JSON.stringify(todos.map(t => {
  const proj = t.project();
  const area = t.area();
  return {
    id: t.id(),
    name: t.name(),
    status: t.status(),
    notes: t.notes() || "",
    tagNames: t.tagNames() || "",
    dueDate: t.dueDate() ? t.dueDate().toISOString() : null,
    activationDate: t.activationDate() ? t.activationDate().toISOString() : null,
    creationDate: t.creationDate() ? t.creationDate().toISOString() : null,
    modificationDate: t.modificationDate() ? t.modificationDate().toISOString() : null,
    completionDate: t.completionDate() ? t.completionDate().toISOString() : null,
    cancellationDate: t.cancellationDate() ? t.cancellationDate().toISOString() : null,
    projectName: proj ? proj.name() : "",
    areaName: area ? area.name() : ""
  };
}));
`

const getTodoScript = `
const things = Application("Things3");
const t = things.toDos.byId("%s");
const proj = t.project();
const area = t.area();
JSON.stringify({
  id: t.id(),
  name: t.name(),
  status: t.status(),
  notes: t.notes() || "",
  tagNames: t.tagNames() || "",
  dueDate: t.dueDate() ? t.dueDate().toISOString() : null,
  activationDate: t.activationDate() ? t.activationDate().toISOString() : null,
  creationDate: t.creationDate() ? t.creationDate().toISOString() : null,
  modificationDate: t.modificationDate() ? t.modificationDate().toISOString() : null,
  completionDate: t.completionDate() ? t.completionDate().toISOString() : null,
  cancellationDate: t.cancellationDate() ? t.cancellationDate().toISOString() : null,
  projectName: proj ? proj.name() : "",
  areaName: area ? area.name() : ""
});
`

const listProjectsScript = `
const things = Application("Things3");
const projects = things.projects();
JSON.stringify(projects.map(p => ({
  id: p.id(),
  name: p.name(),
  status: p.status(),
  notes: p.notes() || ""
})));
`

const getProjectScript = `
const things = Application("Things3");
const p = things.projects.byId("%s");
JSON.stringify({
  id: p.id(),
  name: p.name(),
  status: p.status(),
  notes: p.notes() || ""
});
`

const listTagsScript = `
const things = Application("Things3");
const tags = things.tags();
JSON.stringify(tags.map(t => ({
  id: t.id(),
  name: t.name(),
  parentTag: t.parentTag() ? t.parentTag().name() : ""
})));
`
