package docintel

import (
	"fmt"
	"strings"
	"testing"
)

// A small corpus written by the developer for this evaluation, NOT drawn from real student documents.
// It exists to catch regressions in the rules and to report their accuracy honestly: with 20 documents
// written by the same person who wrote the rules, a high score here says little about unseen documents.
type labelled struct {
	name, want, text string
}

var corpus = []labelled{
	{"syl-cs-1", TypeSyllabus, "Course Syllabus\nCourse Code: CS 2101\nCredits: 4  L-T-P: 3-1-0\nCourse Outcomes\nUnit I: Arrays\nUnit II: Trees\nText Books\nReference Books\nEvaluation Scheme"},
	{"syl-math", TypeSyllabus, "MATH 1002 Engineering Mathematics II\nPrerequisite: Mathematics I\nCredits 4\nModule 1: Matrices\nModule 2: Series\nLearning Outcomes\nTextbooks"},
	{"syl-terse", TypeSyllabus, "Unit 1 Limits\nUnit 2 Derivatives\nUnit 3 Integrals\nReference Books: Thomas Calculus"},
	{"syl-os", TypeSyllabus, "Operating Systems syllabus. Contact hours 45. Course objectives: processes, memory. Unit 1: Processes. Unit 2: Memory. Course outcomes listed below."},
	{"paper-1", TypePastPaper, "END SEMESTER EXAMINATION 2023\nTime Allowed: 3 hours  Maximum Marks: 70\nAnswer all questions.\nSection A\nQ1 Define a deadlock. [5]\nSection B\nQ2 Explain paging. [10]"},
	{"paper-2", TypePastPaper, "Roll No: ____\nQuestion Paper\nAttempt any four of the following. (10 marks)\n1. State Ohm's law.\n2. Derive the expression for resonance."},
	{"paper-3", TypePastPaper, "Mid Semester Examination\nAll questions are compulsory.\nMax. Marks: 30\nSection A\n1. What is a pointer? (2 marks)"},
	{"paper-hard", TypePastPaper, "Examination. Answer all. 1. Define entropy. 2. Define enthalpy."},
	{"asg-1", TypeAssignment, "Assignment 3: Linked lists\nDue date: 14 March. Late submission loses 10%. Plagiarism will be reported.\nProblem statement: implement a stack."},
	{"asg-2", TypeAssignment, "Submit your solution by the deadline. Submission is through the portal. Marks will be deducted for late work. Assignment on sorting."},
	{"asg-hard", TypeAssignment, "Homework: solve the following problems and hand in next Monday. Problem statement is below."},
	{"notes-1", TypeNotes, "Lecture 4: Heaps\nDefinition. A heap is a complete binary tree.\nTheorem. Heapify takes O(n).\nProof. Recall that the height is log n.\nExample: build a heap of 5 items. Key points: ..."},
	{"notes-2", TypeNotes, "In this chapter we study stacks. Note that a stack is LIFO. Definition: a stack supports push and pop. Example: undo. Summary: stacks are simple."},
	{"notes-3", TypeNotes, "Lecture notes on recursion. Definition of recursion. Example: factorial. Figure 2 shows the call stack. Recall that each call has its own frame."},
	{"notes-hard", TypeNotes, "Thermodynamics: the first law says energy is conserved. Heat flows from hot to cold bodies."},
	{"other-1", TypeOther, "Dear all, the canteen will be closed on Friday for maintenance. Regards, Office."},
	{"other-2", TypeOther, "My trip itinerary: fly out on Monday, hotel booked, return Sunday."},
	{"other-3", TypeOther, "Meeting minutes. Attendees: A, B, C. Action items: update the roster."},
	{"other-4", TypeOther, "Recipe: boil water, add pasta, cook for ten minutes, drain."},
	{"mixed", TypeSyllabus, "Syllabus and assignment schedule. Assignment 1 due date in week 3. Credits 3. Unit 1 Basics. Unit 2 Advanced. Reference Books. Course outcomes."},
}

func TestClassifierCorpus(t *testing.T) {
	correct := 0
	var wrong []string
	byType := map[string][3]int{} // tp, fp, fn
	for _, d := range corpus {
		got := Classify(d.text)
		c := byType[d.want]
		g := byType[got.Type]
		if got.Type == d.want {
			correct++
			c[0]++
			byType[d.want] = c
		} else {
			wrong = append(wrong, fmt.Sprintf("%s: want %s got %s (%.2f)", d.name, d.want, got.Type, got.Confidence))
			c[2]++
			byType[d.want] = c
			g = byType[got.Type]
			g[1]++
			byType[got.Type] = g
		}
	}
	t.Logf("accuracy %d/%d", correct, len(corpus))
	for _, typ := range DocTypes {
		c := byType[typ]
		t.Logf("%-14s tp=%d fp=%d fn=%d", typ, c[0], c[1], c[2])
	}
	t.Logf("errors:\n%s", strings.Join(wrong, "\n"))
	if correct < 15 {
		t.Fatalf("accuracy fell to %d/%d", correct, len(corpus))
	}
}
