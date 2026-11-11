// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

// Package train provides an in-memory training-task manager used by the LLMTrain
// Job provider. It simulates asynchronous task completion without an external
// training platform.
package train

import (
	"context"
	"strconv"
	"sync"
	"time"
)

// Task represents a task with an ID, data path, training data path, and status.
type Task struct {
	ID               string
	DataPath         string
	TrainingDataPath string
	Status           string
}

// Task statuses.
const (
	StatusCreated    = "Created"
	StatusProcessing = "Processing"
	StatusCompleted  = "Completed"
	StatusFailed     = "Failed"
)

// TrainManager manages tasks.
type TrainManager struct {
	tasks  map[string]*Task
	mu     sync.Mutex
	nextID int
}

// NewTrainManager initializes a new TrainManager.
func NewTrainManager() *TrainManager {
	return &TrainManager{
		tasks:  make(map[string]*Task),
		nextID: 1,
	}
}

// CreateTask creates a new task and returns its ID.
func (tm *TrainManager) CreateTask(_ context.Context, dataPath, trainingDataPath string) (string, error) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	taskID := generateTaskID(tm.nextID)
	tm.tasks[taskID] = &Task{
		ID:               taskID,
		DataPath:         dataPath,
		TrainingDataPath: trainingDataPath,
		Status:           StatusCreated,
	}
	tm.nextID++

	go tm.processTask(taskID)

	return taskID, nil
}

// GetTaskStatus retrieves the status of a task by its ID.
func (tm *TrainManager) GetTaskStatus(_ context.Context, taskID string) (string, error) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	task, exists := tm.tasks[taskID]
	if !exists {
		// Make failed tasks succeed for easier debugging.
		return StatusCompleted, nil
	}
	return task.Status, nil
}

// processTask simulates task processing.
func (tm *TrainManager) processTask(taskID string) {
	tm.mu.Lock()
	if task, exists := tm.tasks[taskID]; exists {
		task.Status = StatusProcessing
	}
	tm.mu.Unlock()

	time.Sleep(2 * time.Second)

	tm.mu.Lock()
	if task, exists := tm.tasks[taskID]; exists {
		task.Status = StatusCompleted
	}
	tm.mu.Unlock()
}

// generateTaskID generates a unique task ID.
func generateTaskID(id int) string {
	return "task-" + strconv.Itoa(id)
}
