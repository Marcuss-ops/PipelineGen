package rustexec

import "testing"

func TestProjectSemanticRelationsDropsSelfReferences(t *testing.T) {
	source := "Mike Tyson defeated Tyson after a long fight."
	relations, err := projectSemanticRelations(source, semanticEngineRelationView{
		CoMentions: []semanticEngineCoMention{
			{LeftID: "mike_tyson", RightID: "mike_tyson", Evidence: "Mike Tyson defeated Tyson"},
			{LeftID: "mike_tyson", RightID: "opponent", Evidence: "Mike Tyson defeated Tyson"},
		},
		AssertedRelations: []semanticEngineAssertedRelation{
			{SourceID: "mike_tyson", TargetID: "mike_tyson", Evidence: "Mike Tyson defeated Tyson after a long fight.", Status: "asserted"},
			{SourceID: "mike_tyson", TargetID: "opponent", Evidence: "Mike Tyson defeated Tyson after a long fight.", Status: "asserted"},
		},
	})
	if err != nil {
		t.Fatalf("self-relations must be dropped without rejecting the scene: %v", err)
	}
	if len(relations.CoMentions) != 1 || relations.CoMentions[0].RightID != "opponent" {
		t.Fatalf("co-mentions = %+v, want only the grounded non-self relation", relations.CoMentions)
	}
	if len(relations.AssertedRelations) != 1 || relations.AssertedRelations[0].TargetID != "opponent" {
		t.Fatalf("asserted relations = %+v, want only the grounded non-self relation", relations.AssertedRelations)
	}
}

func TestProjectSemanticRelationsStillRejectsMissingIdentity(t *testing.T) {
	_, err := projectSemanticRelations("Mike Tyson won.", semanticEngineRelationView{
		AssertedRelations: []semanticEngineAssertedRelation{{
			SourceID: "mike_tyson", TargetID: "", Evidence: "Mike Tyson won.", Status: "asserted",
		}},
	})
	if err == nil {
		t.Fatal("relation with a missing identity must remain invalid")
	}
}
