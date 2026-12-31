package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

type Config struct {
	Contract int `json:"contract"`
	Settings struct {
		Endpoint string `json:"endpoint"`
		APIKey   string `json:"api_key"`
	} `json:"settings"`
	Projects []struct {
		ID          string `json:"id"`
		Key         string `json:"key"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Tasks       []Task `json:"tasks"`
		Settings    struct {
			TwentyProjectID string `json:"twenty_project_id"`
		} `json:"settings"`
	} `json:"projects"`
}

type Result struct {
	Status  string `json:"status,omitempty"`
	Error   string `json:"error,omitempty"`
	OK      *bool  `json:"ok,omitempty"`
	Message string `json:"message,omitempty"`
}

type Task struct {
	ID           string   `json:"id,omitempty"`
	Title        string   `json:"title,omitempty"`
	Description  string   `json:"description,omitempty"`
	Status       string   `json:"status,omitempty"`
	DueDate      string   `json:"dueDate,omitempty"`
	ProjectID    string   `json:"projectId,omitempty"`
	CustomerID   string   `json:"customerCompanyId,omitempty"`
	CustomerName string   `json:"customerName,omitempty"`
	Hours        float64  `json:"hours,omitempty"`
	Service      []string `json:"service,omitempty"`
}

type Project struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Tasks       []Task `json:"tasks,omitempty"`
}

type SyncInput struct {
	Projects []Project `json:"projects"`
}

func output(v any) {
	_ = json.NewEncoder(os.Stdout).Encode(v)
}

func fail(err error) {
	output(Result{Error: err.Error()})
	os.Exit(1)
}

func request(method, url, token string, payload any) ([]byte, error) {
	var requestBody io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		requestBody = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, url, requestBody)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf(
			"Twenty API returned HTTP %d: %s",
			resp.StatusCode, strings.TrimSpace(string(body)),
		)
	}

	return body, nil
}

func record(body []byte) (map[string]any, error) {
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}
	if data, ok := envelope["data"].(map[string]any); ok {
		return data, nil
	}
	return envelope, nil
}

func records(body []byte) ([]map[string]any, error) {
	var value any
	if err := json.Unmarshal(body, &value); err != nil {
		return nil, err
	}
	items := findRecordItems(value)
	if items == nil {
		return nil, fmt.Errorf("Twenty returned an unexpected list response")
	}
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if row, ok := item.(map[string]any); ok {
			result = append(result, row)
		}
	}
	return result, nil
}

func findRecordItems(value any) []any {
	switch x := value.(type) {
	case []any:
		return x
	case map[string]any:
		for _, key := range []string{"data", "records", "projects", "tasks", "edges", "results"} {
			if child, ok := x[key]; ok {
				if items := findRecordItems(child); items != nil {
					return items
				}
			}
		}
		if node, ok := x["node"]; ok {
			if row, ok := node.(map[string]any); ok {
				return []any{row}
			}
		}
	}
	return nil
}

func listRecords(endpoint, token, collection string) ([]map[string]any, error) {
	body, err := request("GET", endpoint+"/rest/"+collection, token, nil)
	if err != nil {
		return nil, err
	}
	return records(body)
}

func getRecord(endpoint, token, collection, id string) (map[string]any, error) {
	body, err := request("GET", endpoint+"/rest/"+collection+"/"+id, token, nil)
	if err != nil {
		return nil, err
	}
	return record(body)
}

func projectKey(name, id string) string {
	// OpenBoard project keys are limited to five alphanumeric characters.
	// Hashing the Twenty ID keeps the key short and stable across imports.
	sum := sha1.Sum([]byte(name + ":" + id))
	return "T" + strings.ToUpper(fmt.Sprintf("%x", sum[:]))[:4]
}

func openBoardLane(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "done", "completed", "complete", "closed", "cancelled", "canceled", "invoiced":
		return "done"
	case "in progress", "in_progress", "active", "started", "working":
		return "doing"
	case "backlog", "new", "planned":
		return "backlog"
	default:
		return "todo"
	}
}

func importIntoOpenBoard(endpoint string, projects []Project, labelNames map[string]map[string]bool) error {
	openboard := os.Getenv("OPENBOARD")
	if openboard == "" {
		return fmt.Errorf("OpenBoard did not provide the OPENBOARD command")
	}
	var calls strings.Builder
	existing, _ := exec.Command(openboard, "projects", "--json", "-").Output()
	known := map[string]bool{}
	var projectList []map[string]any
	if json.Unmarshal(existing, &projectList) == nil {
		for _, row := range projectList {
			if key, ok := row["key"].(string); ok {
				known[key] = true
				labels := map[string]bool{}
				if values, ok := row["labels"].([]any); ok {
					for _, value := range values {
						if label, ok := value.(string); ok {
							labels[label] = true
						}
						if label, ok := value.(map[string]any); ok {
							if name, ok := label["name"].(string); ok {
								labels[name] = true
							}
						}
					}
				}
				labelNames[key] = labels
			}
		}
	}
	for _, project := range projects {
		key := projectKey(project.Name, project.ID)
		if !known[key] {
			projectArgs := map[string]any{"key": key, "name": project.Name}
			if project.Description != "" {
				projectArgs["description"] = project.Description
			}
			projectCall, _ := json.Marshal(map[string]any{"tool": "create_project", "args": projectArgs})
			calls.Write(projectCall)
			calls.WriteByte('\n')
		}
		if labelNames[key] == nil {
			labelNames[key] = map[string]bool{}
		}
		neededLabels := map[string]bool{}
		for _, task := range project.Tasks {
			if strings.EqualFold(task.Status, "invoiced") {
				neededLabels["Invoiced"] = true
			}
			if task.CustomerID != "" {
				customer := task.CustomerName
				if customer == "" {
					customer = task.CustomerID[:8]
				}
				neededLabels["Customer: "+customer] = true
			}
			for _, service := range task.Service {
				neededLabels["Service: "+service] = true
			}
		}
		for label := range neededLabels {
			if label == "Invoiced" && !neededLabels[label] {
				continue
			}
			if labelNames[key][label] {
				continue
			}
			call, _ := json.Marshal(map[string]any{"tool": "create_label", "args": map[string]any{"project": key, "name": label}})
			calls.Write(call)
			calls.WriteByte('\n')
			labelNames[key][label] = true
		}
		existingTasks, _ := exec.Command(openboard, "tasks", key, "--all", "--json", "-").Output()
		var taskList []map[string]any
		_ = json.Unmarshal(existingTasks, &taskList)
		existingByTitle := map[string]string{}
		for _, row := range taskList {
			title, _ := row["title"].(string)
			id, _ := row["id"].(string)
			if title != "" && id != "" {
				existingByTitle[title] = id
			}
		}
		for _, task := range project.Tasks {
			// Translate Twenty's custom status values to OpenBoard's lane names.
			notes := task.Description
			url := fmt.Sprintf("%s/objects/tasks?panel=%%2Fobject%%2Ftask%%2F%s", strings.TrimRight(endpoint, "/"), task.ID)
			metadata := fmt.Sprintf("\n\n---\n[Open in Twenty](%s)\n%s\n\nCustomer: %s\nHours: %g", url, url, task.CustomerID, task.Hours)
			if len(task.Service) > 0 {
				metadata += "\nService: " + strings.Join(task.Service, ", ")
			}
			if task.ID != "" {
				notes += metadata
			}
			args := map[string]any{
				"project": key,
				"title":   task.Title,
				"status":  openBoardLane(task.Status),
			}
			labels := []string{}
			if task.CustomerID != "" {
				customer := task.CustomerName
				if customer == "" {
					customer = task.CustomerID[:8]
				}
				labels = append(labels, "Customer: "+customer)
			}
			if strings.EqualFold(task.Status, "invoiced") {
				labels = append(labels, "Invoiced")
			}
			for _, service := range task.Service {
				labels = append(labels, "Service: "+service)
			}
			if len(labels) > 0 {
				args["labels"] = labels
			}
			if notes != "" {
				args["notes"] = notes
			}
			tool := "create_task"
			if id := existingByTitle[task.Title]; id != "" {
				tool = "update_task"
				args["id"] = id
				delete(args, "project")
			}
			call, _ := json.Marshal(map[string]any{"tool": tool, "args": args})
			calls.Write(call)
			calls.WriteByte('\n')
		}
	}
	cmd := exec.Command(openboard, "batch")
	cmd.Stdin = strings.NewReader(calls.String())
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("OpenBoard import failed: %s", strings.TrimSpace(string(output)))
	}
	return nil
}

func syncRecord(endpoint, token, collection string, id string, fields map[string]any) (map[string]any, error) {
	path := endpoint + "/rest/" + collection
	method := "POST"
	if id != "" {
		method = "PATCH"
		path += "/" + id
	}
	body, err := request(method, path, token, fields)
	if err != nil {
		return nil, err
	}
	return record(body)
}

func writeBackTEST(openboard, endpoint, token, twentyProject, projectKey, projectName string) error {
	if projectName == "" {
		if output, err := exec.Command(openboard, "projects", "--json", "-").Output(); err == nil {
			var rows []map[string]any
			if json.Unmarshal(output, &rows) == nil {
				for _, row := range rows {
					if row["key"] == projectKey {
						projectName, _ = row["name"].(string)
						break
					}
				}
			}
		}
	}
	if twentyProject == "" || strings.HasPrefix(twentyProject, "YOUR_") {
		rows, err := listRecords(endpoint, token, "projects")
		if err != nil {
			return err
		}
		for _, row := range rows {
			name, _ := row["name"].(string)
			if strings.EqualFold(name, projectName) {
				twentyProject, _ = row["id"].(string)
				break
			}
		}
	}
	if twentyProject == "" || strings.HasPrefix(twentyProject, "YOUR_") {
		return fmt.Errorf("could not resolve Twenty project %q", projectName)
	}
	projectsJSON, err := exec.Command(openboard, "projects", "--json", "-").Output()
	if err != nil {
		return err
	}
	var projects []map[string]any
	if err := json.Unmarshal(projectsJSON, &projects); err != nil {
		return err
	}
	if len(projects) == 0 {
		return nil
	}
	changes, err := exec.Command(openboard, "tasks", projectKey, "--all", "--json", "-").Output()
	if err != nil {
		return err
	}
	tasks, err := listRecords(endpoint, token, "tasks")
	if err != nil {
		return err
	}
	openProjectID := ""
	for _, row := range projects {
		if row["key"] == projectKey {
			openProjectID, _ = row["id"].(string)
			break
		}
	}
	if deletionLines, err := exec.Command(openboard, "changes", "--connector", "twenty").Output(); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(deletionLines)), "\n") {
			var change map[string]any
			if line == "" || json.Unmarshal([]byte(line), &change) != nil || change["entity"] != "task" || change["op"] != "delete" || change["project_id"] != openProjectID {
				continue
			}
			old, _ := change["old"].(map[string]any)
			title, _ := old["title"].(string)
			for _, task := range tasks {
				if task["projectId"] == twentyProject && task["title"] == title {
					id, _ := task["id"].(string)
					if _, err := request("DELETE", endpoint+"/rest/tasks/"+id, token, nil); err != nil {
						return err
					}
				}
			}
		}
	}
	byTitle := map[string]map[string]any{}
	for _, task := range tasks {
		if task["projectId"] == twentyProject {
			if title, ok := task["title"].(string); ok {
				byTitle[title] = task
			}
		}
	}
	var openTasks []map[string]any
	if json.Unmarshal(changes, &openTasks) != nil {
		return fmt.Errorf("could not read OpenBoard tasks")
	}
	for _, fresh := range openTasks {
		title, _ := fresh["title"].(string)
		if title == "" {
			continue
		}
		status, _ := fresh["status"].(string)
		fields := map[string]any{"title": title, "projectId": twentyProject}
		if notes, ok := fresh["notes"].(string); ok {
			fields["description"] = notes
		}
		if status == "done" {
			fields["status"] = "DONE"
		} else if status == "doing" {
			fields["status"] = "IN_PROGRESS"
		} else if status == "backlog" {
			fields["status"] = "BACKLOG"
		} else {
			fields["status"] = "TODO"
		}
		if existing := byTitle[title]; existing != nil {
			if existing["status"] == "INVOICED" {
				delete(fields, "status")
			}
			id, _ := existing["id"].(string)
			if _, err := syncRecord(endpoint, token, "tasks", id, fields); err != nil {
				return err
			}
		} else if _, err := syncRecord(endpoint, token, "tasks", "", fields); err != nil {
			return err
		}
	}
	return nil
}

func findObjects(v any, found map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		name, ok := x["nameSingular"].(string)
		if ok {
			found[strings.ToLower(name)] = true
		}
		for _, child := range x {
			findObjects(child, found)
		}
	case []any:
		for _, child := range x {
			findObjects(child, found)
		}
	}
}

func main() {
	if len(os.Args) != 2 {
		fail(fmt.Errorf("expected run or check"))
	}

	var cfg Config
	if err := json.NewDecoder(os.Stdin).Decode(&cfg); err != nil {
		fail(err)
	}

	endpoint := strings.TrimRight(cfg.Settings.Endpoint, "/")
	if endpoint == "" || cfg.Settings.APIKey == "" {
		fail(fmt.Errorf("configure CRM URL and API key"))
	}

	if os.Args[1] != "run" && os.Args[1] != "check" {
		fail(fmt.Errorf("unsupported command"))
	}

	body, err := request(
		"GET",
		endpoint+"/rest/metadata/objects",
		cfg.Settings.APIKey,
		nil,
	)
	if err != nil {
		fail(err)
	}

	var data any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()

	if err := decoder.Decode(&data); err != nil {
		fail(err)
	}

	found := map[string]bool{}
	findObjects(data, found)

	if !found["project"] || !found["task"] {
		fail(fmt.Errorf(
			"could not discover both project and task objects; inspect metadata response",
		))
	}

	if os.Args[1] == "check" {
		ok := true
		output(Result{
			OK:      &ok,
			Message: "Connected to Twenty. Project and Task objects discovered.",
		})
		return
	}
	if output, err := exec.Command(os.Getenv("OPENBOARD"), "projects", "--json", "-").Output(); err == nil {
		var openProjects []map[string]any
		if json.Unmarshal(output, &openProjects) == nil {
			for _, project := range openProjects {
				key, _ := project["key"].(string)
				name, _ := project["name"].(string)
				if key == "" {
					continue
				}
				if err := writeBackTEST(os.Getenv("OPENBOARD"), endpoint, cfg.Settings.APIKey, "", key, name); err != nil {
					fail(err)
				}
			}
		}
	}

	projectRows, err := listRecords(endpoint, cfg.Settings.APIKey, "projects")
	if err != nil {
		fail(err)
	}
	taskRows, err := listRecords(endpoint, cfg.Settings.APIKey, "tasks")
	if err != nil {
		fail(err)
	}
	projects := make([]Project, 0, len(projectRows))
	byID := make(map[string]int, len(projectRows))
	for _, row := range projectRows {
		id, _ := row["id"].(string)
		name, _ := row["name"].(string)
		if name == "" {
			name, _ = row["title"].(string)
		}
		description, _ := row["description"].(string)
		byID[id] = len(projects)
		projects = append(projects, Project{ID: id, Name: name, Description: description, Tasks: []Task{}})
	}
	for _, row := range taskRows {
		projectID, _ := row["projectId"].(string)
		if projectID == "" {
			projectID, _ = row["project_id"].(string)
		}
		index, ok := byID[projectID]
		if !ok {
			continue
		}
		task := Task{ProjectID: projectID}
		task.ID, _ = row["id"].(string)
		task.Title, _ = row["title"].(string)
		task.Description, _ = row["description"].(string)
		if task.Description == "" {
			if body, ok := row["bodyV2"].(map[string]any); ok {
				task.Description, _ = body["markdown"].(string)
			}
		}
		task.CustomerID, _ = row["customerCompanyId"].(string)
		if hours, ok := row["hours"].(float64); ok {
			task.Hours = hours
		}
		if services, ok := row["service"].([]any); ok {
			for _, service := range services {
				if value, ok := service.(string); ok {
					task.Service = append(task.Service, value)
				}
			}
		}
		task.Status, _ = row["status"].(string)
		task.DueDate, _ = row["dueDate"].(string)
		projects[index].Tasks = append(projects[index].Tasks, task)
	}
	companies := map[string]string{}
	for i := range projects {
		for j := range projects[i].Tasks {
			id := projects[i].Tasks[j].CustomerID
			if id == "" {
				continue
			}
			if _, ok := companies[id]; ok {
				projects[i].Tasks[j].CustomerName = companies[id]
				continue
			}
			company, err := getRecord(endpoint, cfg.Settings.APIKey, "companies", id)
			if err == nil {
				name, _ := company["name"].(string)
				if name == "" {
					name, _ = company["displayName"].(string)
				}
				companies[id] = name
				projects[i].Tasks[j].CustomerName = name
			}
		}
	}
	if err := importIntoOpenBoard(endpoint, projects, map[string]map[string]bool{}); err != nil {
		fail(err)
	}
	output(map[string]any{"status": fmt.Sprintf("Imported %d projects and %d tasks from Twenty", len(projects), len(taskRows))})
}
