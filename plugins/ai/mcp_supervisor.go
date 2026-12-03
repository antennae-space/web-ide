package ai

import (
	"os"

	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/pod/assistant"
	"antennae.space/ide/pod/runtime"
)

func supervisorExecution(r *assistantRun) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.chat.SupervisorExecution()
}

func (s *A) readToolText(r *assistantRun, rt *runtime.Runtime, path string) (*runtime.FileContent, error) {
	if !supervisorExecution(r) {
		return readText(rt, path)
	}
	rel, err := s.mcpFilePath(rt, path, true)
	if err != nil {
		return nil, err
	}
	return mcpReadText(rt.Root, rel)
}

func (s *A) saveToolText(r *assistantRun, rt *runtime.Runtime, path, content string, f runtime.Format) error {
	if !supervisorExecution(r) {
		return save(rt, path, content, f)
	}
	if _, err := s.mcpFilePath(rt, path, true); err != nil {
		return err
	}
	root, err := os.OpenRoot(rt.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	_, err = rt.WriteRooted(root, path, content, f)
	return err
}

func (s *A) supervisorConversation(r *assistantRun, id string) (*engine.Chat, error) {
	c, err := s.loadChat(r.loc, id)
	if err != nil || c.MCPOwner != r.delegationOwner || c.MCPProject != r.project ||
		c.Delegation == nil || c.Delegation.Parent != "" {
		return nil, errMCPConversation
	}
	return c, nil
}

func (s *A) checkSupervisorTicketTool(r *assistantRun, ref *runtimeRef, name string, a assistant.Args) error {
	if name == "action_card" && a.Str("kind") == "open_conversation" {
		_, err := s.supervisorConversation(r, a.Str("chat"))
		return err
	}
	ticket := int64(a.Num("id"))
	if name == "action_card" {
		ticket = int64(a.Num("ticket"))
	}
	if ref.rt.P.Parent == "" || ticket > 0 && ticket == ref.rt.P.Ticket {
		return nil
	}
	return assistant.Usagef("the ticket is outside the Assistant delegation")
}
