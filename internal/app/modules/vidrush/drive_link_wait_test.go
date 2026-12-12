package vidrush

import (
	"context"
	"testing"
	"time"
)

func TestAwaitDriveLinkObservesAsynchronousProjection(t *testing.T) {
	db := newContentReuseDB(t)
	if _, err := db.Exec(`INSERT INTO media_assets (id) VALUES ('asset-async-wait')`); err != nil {
		t.Fatal(err)
	}
	finalizer := &vidRushArtifactFinalizer{mediaDB: db}

	go func() {
		time.Sleep(80 * time.Millisecond)
		_, _ = db.Exec(`UPDATE media_assets SET drive_link = ? WHERE id = ?`,
			"https://drive.google.com/file/d/async-wait/view", "asset-async-wait")
	}()

	link, err := finalizer.AwaitDriveLink(context.Background(), "asset-async-wait", 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if link != "https://drive.google.com/file/d/async-wait/view" {
		t.Fatalf("link = %q, want the projected Drive link", link)
	}
}

func TestAwaitDriveLinkIsBounded(t *testing.T) {
	db := newContentReuseDB(t)
	if _, err := db.Exec(`INSERT INTO media_assets (id) VALUES ('asset-async-missing')`); err != nil {
		t.Fatal(err)
	}
	finalizer := &vidRushArtifactFinalizer{mediaDB: db}

	started := time.Now()
	if _, err := finalizer.AwaitDriveLink(context.Background(), "asset-async-missing", 120*time.Millisecond); err == nil {
		t.Fatal("expected a bounded timeout when the outbox never projects a link")
	}
	if elapsed := time.Since(started); elapsed < 100*time.Millisecond {
		t.Fatalf("AwaitDriveLink returned after %s, want it to wait for the bounded timeout", elapsed)
	}
}
