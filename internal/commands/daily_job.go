package commands

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"ashveil/internal/db"
)

// Job definition
type Job struct {
	ID     string
	Name   string
	Target int // messages/commands needed
	Reward int64
}

var jobList = []Job{
	{ID: "kurir", Name: "Kurir", Target: 10, Reward: 500},
	{ID: "pedagang", Name: "Pedagang", Target: 15, Reward: 750},
	{ID: "penjaga", Name: "Penjaga Toko", Target: 12, Reward: 600},
	{ID: "tukang_cat", Name: "Tukang Cat", Target: 8, Reward: 400},
	{ID: "pamong_sadu", Name: "Pamong Sadu", Target: 20, Reward: 1000},
}

// GetDailyJob picks random available job for user.
func GetDailyJob() (job Job) {
	return jobList[rand.Intn(len(jobList))]
}

// ClaimJobReward claim job reward.
func ClaimJobReward(wallet *db.DB, userID string, nowMs int64) (earned int64, err error) {
	// check daily job status
	jobID, lastClaim, err := wallet.GetDailyJob(userID)
	if err != nil {
		return 0, err
	}
	if lastClaim == 0 {
		return 0, fmt.Errorf("tidak ada job aktif")
	}

	// get job reward
	var reward int64
	for _, j := range jobList {
		if j.ID == jobID {
			reward = j.Reward
			break
		}
	}
	if reward == 0 {
		return 0, fmt.Errorf("job tidak ditemukan")
	}

	// credit reward with cap
	_, _, err = wallet.AddCoinsWithCap(userID, reward, false)
	if err != nil {
		return 0, err
	}

	// reset job
	if err := wallet.ResetDailyJob(userID); err != nil {
		return 0, err
	}

	return reward, nil
}

// FormatJobList returns formatted list of available jobs.
func FormatJobList() string {
	var sb strings.Builder
	sb.WriteString("*Available Daily Jobs:*\n")
	for i, j := range jobList {
		sb.WriteString(fmt.Sprintf("%d. *%s* - Target: %d task(s) | Reward: %d koin\n", i+1, j.Name, j.Target, j.Reward))
	}
	return sb.String()
}

// JobProgressMessage builds progress message for current job.
func JobProgressMessage(jobID string, current, target int) string {
	job := FindJobByID(jobID)
	if job.ID == "" {
		return "Job tidak valid"
	}
	percent := (current * 100) / target
	return fmt.Sprintf("*Job: %s*\nProgress: %d/%d (%d%%)\nReward: %d koin", job.Name, current, target, percent, job.Reward)
}

// FindJobByID returns job by id (exported for bot handler).
func FindJobByID(id string) Job {
	for _, j := range jobList {
		if j.ID == id {
			return j
		}
	}
	return Job{}
}

// GenerateRandomJobID returns random job ID.
func GenerateRandomJobID() string {
	return jobList[rand.Intn(len(jobList))].ID
}

// init seeds rand with current time.
func init() {
	rand.Seed(time.Now().UnixNano())
}
