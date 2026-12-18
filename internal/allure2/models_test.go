package allure2

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/lamoda/gonkey/v2/internal/testutils"
)

func TestNewResult(t *testing.T) {
	result := NewResult("Test Name", "/tmp")

	testutils.Assert(t).NotEmpty(result.UUID, "UUID should be generated")
	testutils.Assert(t).Equal("Test Name", result.Name)
	testutils.Assert(t).Equal("Test Name", result.FullName)
	testutils.Assert(t).NotEmpty(result.HistoryID, "HistoryID should be generated")
	testutils.Assert(t).Equal(StatusUnknown, result.Status)
	testutils.Assert(t).Equal(StageRunning, result.Stage)
	testutils.Assert(t).Greater(result.Start, int64(0), "Start timestamp should be set")
	testutils.Assert(t).Equal(int64(0), result.Stop, "Stop should not be set initially")
}

func TestResultFinish(t *testing.T) {
	result := NewResult("Test", "/tmp")
	initialStart := result.Start

	result.Finish()

	testutils.Assert(t).Greater(result.Stop, int64(0), "Stop timestamp should be set")
	testutils.Assert(t).GreaterOrEqual(result.Stop, initialStart, "Stop should be >= Start")
	testutils.Assert(t).Equal(StageFinished, result.Stage)
}

func TestResultWithMethods(t *testing.T) {
	result := NewResult("Test", "/tmp")

	result.
		WithDescription("Test description").
		WithStatus(StatusPassed).
		AddLabel(LabelSeverity, "critical").
		AddLabel(LabelFeature, "authentication").
		AddLink("User Story", "https://jira.example.com/US-123", LinkTypeIssue).
		AddParameter("environment", "staging")

	testutils.Assert(t).Equal("Test description", result.Description)
	testutils.Assert(t).Equal(StatusPassed, result.Status)
	testutils.Assert(t).Len(result.Labels, 2)
	testutils.Assert(t).Len(result.Links, 1)
	testutils.Assert(t).Len(result.Parameters, 1)
}

func TestResultAddAttachment(t *testing.T) {
	tmpDir := t.TempDir()

	result := NewResult("Test", tmpDir)
	content := "Request body content"

	err := result.AddAttachment("Request", content, MimeTypeTextPlain)
	testutils.Require(t).NoError(err)

	testutils.Require(t).Len(result.Attachments, 1)
	attachment := result.Attachments[0]
	testutils.Assert(t).Equal("Request", attachment.Name)
	testutils.Assert(t).Equal(MimeTypeTextPlain, attachment.Type)
	testutils.Assert(t).NotEmpty(attachment.Source)

	attachmentPath := filepath.Join(tmpDir, attachment.Source)
	data, err := os.ReadFile(attachmentPath)
	testutils.Require(t).NoError(err)
	testutils.Assert(t).Equal(content, string(data))
}

func TestResultSave(t *testing.T) {
	tmpDir := t.TempDir()

	result := NewResult("Test Save", tmpDir)
	result.
		WithDescription("Test description").
		WithStatus(StatusPassed).
		AddLabel(LabelSeverity, "critical")

	err := result.Save()
	testutils.Require(t).NoError(err)

	resultFile := filepath.Join(tmpDir, result.UUID+"-result.json")
	testutils.Assert(t).FileExists(resultFile)

	data, err := os.ReadFile(resultFile)
	testutils.Require(t).NoError(err)

	var loaded Result
	err = json.Unmarshal(data, &loaded)
	testutils.Require(t).NoError(err)

	testutils.Assert(t).Equal(result.UUID, loaded.UUID)
	testutils.Assert(t).Equal(result.Name, loaded.Name)
	testutils.Assert(t).Equal(result.Status, loaded.Status)
	testutils.Assert(t).Equal(result.Description, loaded.Description)
	testutils.Assert(t).Greater(loaded.Stop, int64(0), "Stop should be set after Save")
	testutils.Assert(t).Len(loaded.Labels, 1)
}

func TestResultJSONStructure(t *testing.T) {
	result := NewResult("JSON Test", "/tmp")
	result.
		WithDescription("Test JSON structure").
		WithStatus(StatusFailed).
		WithStatusDetails("Assertion failed", "stack trace here").
		AddLabel(LabelSeverity, "blocker").
		AddLabel(LabelFeature, "api").
		AddLink("Bug", "https://jira.example.com/BUG-789", LinkTypeIssue).
		AddParameter("version", "1.0.0")

	result.Attachments = []Attachment{
		{Name: "Request", Source: "req-123.txt", Type: MimeTypeTextPlain},
	}
	result.Finish()

	data, err := json.MarshalIndent(result, "", "  ")
	testutils.Require(t).NoError(err)

	var jsonMap map[string]any
	err = json.Unmarshal(data, &jsonMap)
	testutils.Require(t).NoError(err)

	// Allure 2 required fields
	testutils.Assert(t).Contains(jsonMap, "uuid")
	testutils.Assert(t).Contains(jsonMap, "name")
	testutils.Assert(t).Contains(jsonMap, "status")
	testutils.Assert(t).Contains(jsonMap, "start")
	testutils.Assert(t).Contains(jsonMap, "stop")
	testutils.Assert(t).Contains(jsonMap, "labels")
	testutils.Assert(t).Contains(jsonMap, "links")
	testutils.Assert(t).Contains(jsonMap, "parameters")
	testutils.Assert(t).Contains(jsonMap, "attachments")
	testutils.Assert(t).Contains(jsonMap, "statusDetails")

	statusDetails := jsonMap["statusDetails"].(map[string]any)
	testutils.Assert(t).Equal("Assertion failed", statusDetails["message"])
	testutils.Assert(t).Equal("stack trace here", statusDetails["trace"])
}

func TestResultOmitEmptyFields(t *testing.T) {
	result := NewResult("Minimal Test", "/tmp")
	result.WithStatus(StatusPassed)
	result.Finish()

	data, err := json.Marshal(result)
	testutils.Require(t).NoError(err)

	var jsonMap map[string]any
	err = json.Unmarshal(data, &jsonMap)
	testutils.Require(t).NoError(err)

	testutils.Assert(t).Contains(jsonMap, "uuid")
	testutils.Assert(t).Contains(jsonMap, "name")
	testutils.Assert(t).Contains(jsonMap, "status")
	testutils.Assert(t).Contains(jsonMap, "start")
	testutils.Assert(t).Contains(jsonMap, "stop")

	// Empty fields should be omitted
	_, hasDescription := jsonMap["description"]
	testutils.Assert(t).False(hasDescription, "Empty description should be omitted")

	_, hasStatusDetails := jsonMap["statusDetails"]
	testutils.Assert(t).False(hasStatusDetails, "Nil statusDetails should be omitted")
}

func TestLabelHelpers(t *testing.T) {
	tests := []struct {
		name     string
		fn       func(string) Label
		value    string
		expected Label
	}{
		{"Severity", NewSeverityLabel, "critical", Label{Name: LabelSeverity, Value: "critical"}},
		{"Feature", NewFeatureLabel, "auth", Label{Name: LabelFeature, Value: "auth"}},
		{"Story", NewStoryLabel, "login", Label{Name: LabelStory, Value: "login"}},
		{"Epic", NewEpicLabel, "security", Label{Name: LabelEpic, Value: "security"}},
		{"Owner", NewOwnerLabel, "team-api", Label{Name: LabelOwner, Value: "team-api"}},
		{"Tag", NewTagLabel, "smoke", Label{Name: LabelTag, Value: "smoke"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label := tt.fn(tt.value)
			testutils.Assert(t).Equal(tt.expected, label)
		})
	}
}

func TestGetFileExtension(t *testing.T) {
	tests := []struct {
		mimeType string
		expected string
	}{
		{MimeTypeTextPlain, "txt"},
		{MimeTypeTextHTML, "html"},
		{MimeTypeApplicationJSON, "json"},
		{MimeTypeApplicationXML, "xml"},
		{MimeTypeImagePNG, "png"},
		{MimeTypeImageJPEG, "jpg"},
		{"application/octet-stream", "txt"}, // default
	}

	for _, tt := range tests {
		t.Run(tt.mimeType, func(t *testing.T) {
			ext := getFileExtension(tt.mimeType)
			testutils.Assert(t).Equal(tt.expected, ext)
		})
	}
}

func TestGenerateHistoryID(t *testing.T) {
	// Same name should generate same history ID
	id1 := generateHistoryID("Test Name")
	id2 := generateHistoryID("Test Name")
	testutils.Assert(t).Equal(id1, id2, "Same name should produce same history ID")

	// Different names should generate different history IDs
	id3 := generateHistoryID("Different Test")
	testutils.Assert(t).NotEqual(id1, id3, "Different names should produce different history IDs")

	// History ID should be a valid hex string (MD5)
	testutils.Assert(t).Len(id1, 32, "MD5 hash should be 32 characters")
}

func TestResultWithStatusDetails(t *testing.T) {
	result := NewResult("Test", "/tmp")
	result.WithStatusDetails("Error message", "Full stack trace")

	testutils.Require(t).NotNil(result.StatusDetails)
	testutils.Assert(t).Equal("Error message", result.StatusDetails.Message)
	testutils.Assert(t).Equal("Full stack trace", result.StatusDetails.Trace)
}

func TestAddLabels(t *testing.T) {
	result := NewResult("Test", "/tmp")

	labels := []Label{
		NewSeverityLabel("critical"),
		NewFeatureLabel("api"),
		NewEpicLabel("authentication"),
	}

	result.AddLabels(labels...)

	testutils.Assert(t).Len(result.Labels, 3)
	testutils.Assert(t).Equal(LabelSeverity, result.Labels[0].Name)
	testutils.Assert(t).Equal(LabelFeature, result.Labels[1].Name)
	testutils.Assert(t).Equal(LabelEpic, result.Labels[2].Name)
}

func TestMultipleAttachments(t *testing.T) {
	tmpDir := t.TempDir()
	result := NewResult("Test", tmpDir)

	err := result.AddAttachment("Request", "POST /api/users", MimeTypeTextPlain)
	testutils.Require(t).NoError(err)

	err = result.AddAttachment("Response", `{"id": 123}`, MimeTypeApplicationJSON)
	testutils.Require(t).NoError(err)

	err = result.AddAttachment("SQL Query", "SELECT * FROM users", MimeTypeTextPlain)
	testutils.Require(t).NoError(err)

	testutils.Assert(t).Len(result.Attachments, 3)

	for _, attachment := range result.Attachments {
		attachmentPath := filepath.Join(tmpDir, attachment.Source)
		testutils.Assert(t).FileExists(attachmentPath)
	}
}

func TestFormatContentIfJSON(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		mimeType string
		expected string
	}{
		{
			name:     "valid compact JSON should be formatted",
			content:  `{"id":123,"name":"test","nested":{"key":"value"}}`,
			mimeType: MimeTypeApplicationJSON,
			expected: "{\n  \"id\": 123,\n  \"name\": \"test\",\n  \"nested\": {\n    \"key\": \"value\"\n  }\n}",
		},
		{
			name:     "invalid JSON should return as-is",
			content:  `{"invalid": json}`,
			mimeType: MimeTypeApplicationJSON,
			expected: `{"invalid": json}`,
		},
		{
			name:     "JSON array should be formatted",
			content:  `[{"id":1},{"id":2}]`,
			mimeType: MimeTypeApplicationJSON,
			expected: "[\n  {\n    \"id\": 1\n  },\n  {\n    \"id\": 2\n  }\n]",
		},
		{
			name:     "non-JSON mime type should return as-is",
			content:  `{"id":123}`,
			mimeType: MimeTypeTextPlain,
			expected: `{"id":123}`,
		},
		{
			name:     "empty JSON object should be formatted",
			content:  `{}`,
			mimeType: MimeTypeApplicationJSON,
			expected: "{}",
		},
		{
			name:     "empty JSON array should be formatted",
			content:  `[]`,
			mimeType: MimeTypeApplicationJSON,
			expected: "[]",
		},
		{
			name:     "JSON with unicode should be formatted",
			content:  `{"name":"тест","emoji":"😀"}`,
			mimeType: MimeTypeApplicationJSON,
			expected: "{\n  \"emoji\": \"😀\",\n  \"name\": \"тест\"\n}",
		},
		{
			name:     "already formatted JSON should be re-formatted consistently",
			content:  "{\n  \"id\": 123\n}",
			mimeType: MimeTypeApplicationJSON,
			expected: "{\n  \"id\": 123\n}",
		},
		{
			name:     "JSON with special characters should be formatted",
			content:  `{"path":"C:\\Users\\test","url":"https://example.com/api?q=1&p=2"}`,
			mimeType: MimeTypeApplicationJSON,
			expected: "{\n  \"path\": \"C:\\\\Users\\\\test\",\n  \"url\": \"https://example.com/api?q=1\\u0026p=2\"\n}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatContentIfJSON(tt.content, tt.mimeType)
			testutils.Assert(t).Equal(tt.expected, result)
		})
	}
}

func TestAddAttachment_JSONFormatting(t *testing.T) {
	tmpDir := t.TempDir()
	result := NewResult("Test", tmpDir)

	compactJSON := `{"id":123,"name":"test","data":{"nested":"value"}}`

	err := result.AddAttachment("Response", compactJSON, MimeTypeApplicationJSON)
	testutils.Require(t).NoError(err)

	attachmentPath := filepath.Join(tmpDir, result.Attachments[0].Source)
	content, err := os.ReadFile(attachmentPath)
	testutils.Require(t).NoError(err)

	var data any
	err = json.Unmarshal(content, &data)
	testutils.Require(t).NoError(err, "Attachment content should be valid JSON")

	contentStr := string(content)
	testutils.Assert(t).Contains(contentStr, "\n", "Formatted JSON should contain newlines")
	testutils.Assert(t).Contains(contentStr, "  ", "Formatted JSON should contain indentation")
}

func TestStepAddAttachment_JSONFormatting(t *testing.T) {
	tmpDir := t.TempDir()
	result := NewResult("Test", tmpDir)

	step := result.StartStep("Test Step")

	compactJSON := `{"status":"ok","items":[1,2,3]}`

	err := step.AddAttachment("Data", compactJSON, MimeTypeApplicationJSON, tmpDir)
	testutils.Require(t).NoError(err)

	attachmentPath := filepath.Join(tmpDir, step.Attachments[0].Source)
	content, err := os.ReadFile(attachmentPath)
	testutils.Require(t).NoError(err)

	var data any
	err = json.Unmarshal(content, &data)
	testutils.Require(t).NoError(err, "Attachment content should be valid JSON")

	contentStr := string(content)
	testutils.Assert(t).Contains(contentStr, "\n", "Formatted JSON should contain newlines")
	testutils.Assert(t).Contains(contentStr, "  ", "Formatted JSON should contain indentation")
}

func TestAddAttachment_InvalidJSONPreserved(t *testing.T) {
	tmpDir := t.TempDir()
	result := NewResult("Test", tmpDir)

	invalidJSON := `{"invalid": json}`

	err := result.AddAttachment("Invalid Response", invalidJSON, MimeTypeApplicationJSON)
	testutils.Require(t).NoError(err)

	attachmentPath := filepath.Join(tmpDir, result.Attachments[0].Source)
	content, err := os.ReadFile(attachmentPath)
	testutils.Require(t).NoError(err)

	testutils.Assert(t).Equal(invalidJSON, string(content), "Invalid JSON should be preserved unchanged")
}

func TestStepAddAttachment_InvalidJSONPreserved(t *testing.T) {
	tmpDir := t.TempDir()
	result := NewResult("Test", tmpDir)

	step := result.StartStep("Test Step")
	invalidJSON := `{"broken": json content}`

	err := step.AddAttachment("Invalid Data", invalidJSON, MimeTypeApplicationJSON, tmpDir)
	testutils.Require(t).NoError(err)

	attachmentPath := filepath.Join(tmpDir, step.Attachments[0].Source)
	content, err := os.ReadFile(attachmentPath)
	testutils.Require(t).NoError(err)

	testutils.Assert(t).Equal(invalidJSON, string(content), "Invalid JSON should be preserved unchanged")
}

func TestAddAttachment_NonJSONMimeTypeNotFormatted(t *testing.T) {
	tmpDir := t.TempDir()
	result := NewResult("Test", tmpDir)

	jsonLikeContent := `{"id":123,"name":"test"}`

	err := result.AddAttachment("Plain Text", jsonLikeContent, MimeTypeTextPlain)
	testutils.Require(t).NoError(err)

	attachmentPath := filepath.Join(tmpDir, result.Attachments[0].Source)
	content, err := os.ReadFile(attachmentPath)
	testutils.Require(t).NoError(err)

	testutils.Assert(t).Equal(jsonLikeContent, string(content), "Non-JSON mime type should not be formatted")
	testutils.Assert(t).NotContains(string(content), "\n", "Should not contain newlines")
}
