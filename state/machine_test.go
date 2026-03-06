package state

import (
	"fmt"
	"sync"
	"testing"
)

func assertEqual(t *testing.T, got, want any) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestNewMachine(t *testing.T) {
	t.Parallel()
	m := New(t.TempDir())
	s := m.State()
	assertEqual(t, s.Phase, Idle)
	if s.ID == "" {
		t.Error("expected non-empty ID")
	}
}

func TestTransition_HappyPath(t *testing.T) {
	t.Parallel()
	transitions := []Phase{Planning, Execution, Validation, Done, Idle}
	m := New(t.TempDir())

	for _, to := range transitions {
		if err := m.Transition(to); err != nil {
			t.Fatalf("transition to %s: %v", to, err)
		}
		assertEqual(t, m.State().Phase, to)
	}
}

func TestTransition_Invalid(t *testing.T) {
	t.Parallel()
	m := New(t.TempDir())
	err := m.Transition(Execution)
	if err == nil {
		t.Fatal("expected error for invalid transition Idle→Execution")
	}
}

func TestPause_Resume(t *testing.T) {
	t.Parallel()
	m := New(t.TempDir())
	m.Transition(Planning)
	m.Transition(Execution)

	if err := m.Pause(); err != nil {
		t.Fatal(err)
	}
	s := m.State()
	assertEqual(t, s.Phase, Paused)
	assertEqual(t, s.PreviousPhase, Execution)

	if err := m.Resume(); err != nil {
		t.Fatal(err)
	}
	s = m.State()
	assertEqual(t, s.Phase, Execution)
	assertEqual(t, s.PreviousPhase, Phase(""))
}

func TestPause_FromIdle_Error(t *testing.T) {
	t.Parallel()
	m := New(t.TempDir())
	if err := m.Pause(); err == nil {
		t.Fatal("expected error pausing from Idle")
	}
}

func TestResume_NotPaused_Error(t *testing.T) {
	t.Parallel()
	m := New(t.TempDir())
	if err := m.Resume(); err == nil {
		t.Fatal("expected error resuming when not paused")
	}
}

func TestSetPlan_AdvanceStep(t *testing.T) {
	t.Parallel()
	m := New(t.TempDir())
	if err := m.SetPlan([]Step{
		{Description: "s1"},
		{Description: "s2"},
		{Description: "s3"},
	}); err != nil {
		t.Fatal(err)
	}

	s := m.State()
	assertEqual(t, s.Plan[0].Status, "active")
	assertEqual(t, s.CurrentStep, 0)

	if err := m.AdvanceStep(); err != nil {
		t.Fatal(err)
	}
	s = m.State()
	assertEqual(t, s.Plan[0].Status, "done")
	assertEqual(t, s.Plan[1].Status, "active")
	assertEqual(t, s.CurrentStep, 1)

	if err := m.AdvanceStep(); err != nil {
		t.Fatal(err)
	}
	s = m.State()
	assertEqual(t, s.Plan[1].Status, "done")
	assertEqual(t, s.Plan[2].Status, "active")
	assertEqual(t, s.CurrentStep, 2)
}

func TestAdvanceStep_NoPlan(t *testing.T) {
	t.Parallel()
	m := New(t.TempDir())
	if err := m.AdvanceStep(); err == nil {
		t.Fatal("expected error advancing without plan")
	}
}

func TestFailStep(t *testing.T) {
	t.Parallel()
	m := New(t.TempDir())
	if err := m.SetPlan([]Step{{Description: "only"}}); err != nil {
		t.Fatal(err)
	}

	if err := m.FailStep("something broke"); err != nil {
		t.Fatal(err)
	}
	s := m.State()
	assertEqual(t, s.Plan[0].Status, "failed")
	assertEqual(t, s.Plan[0].Result, "something broke")
}

func TestPersistence(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	m := New(dir)
	m.Transition(Planning)
	if err := m.SetPlan([]Step{{Description: "s1"}, {Description: "s2"}}); err != nil {
		t.Fatal(err)
	}

	path := fmt.Sprintf("%s/task-%s.json", dir, m.State().ID)
	m2, err := LoadFromDisk(path)
	if err != nil {
		t.Fatal(err)
	}

	s2 := m2.State()
	assertEqual(t, s2.Phase, Planning)
	assertEqual(t, len(s2.Plan), 2)
	assertEqual(t, s2.CurrentStep, 0)
}

func TestConcurrency(t *testing.T) {
	t.Parallel()
	m := New(t.TempDir())

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = m.Transition(Planning)
			_ = m.State()
			_ = m.Transition(Execution)
			_ = m.State()
		}()
	}
	wg.Wait()
}
