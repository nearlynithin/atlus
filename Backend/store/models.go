package store

type PuzzleVersion struct {
	ID         int64
	LevelID    int
	Version    int
	QuestionMD string
}

type Assignment struct {
	ID              int64
	GithubID        int64
	PuzzleVersionID int64
	LevelID         int
	Status          string
	Input           string
	ExpectedOutput  string
}
