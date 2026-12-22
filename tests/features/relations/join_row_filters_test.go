package relations

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/internal/testdb"
	"github.com/skudra-go/ant/tests/features/fixture"
)

// A join table that is a model with a soft delete: a deleted enrollment is not
// a link, and linking the pair again brings the same row back.
type WorkshopEnrollment struct {
	ant.Base
	AttendeeID int64
	WorkshopID int64
	DeletedAt  ant.DeletedAt
}

func (WorkshopEnrollment) Configure(b *ant.ModelBuilder[WorkshopEnrollment]) {
	b.Table("enrollments")
}

type Attendee struct {
	ID        int64
	Name      string
	Workshops []Workshop
}

func (Attendee) Configure(b *ant.ModelBuilder[Attendee]) {
	b.ManyToMany(&Attendees.Workshops).
		Through("enrollments").
		PivotColumns("attendee_id", "workshop_id")
}

type Workshop struct {
	ID        int64
	Title     string
	Attendees []Attendee
}

func (Workshop) Configure(b *ant.ModelBuilder[Workshop]) {
	b.ManyToMany(&Workshops.Attendees).
		Through("enrollments").
		PivotColumns("workshop_id", "attendee_id")
}

var (
	Attendees   = ant.Fields[Attendee]()
	Workshops   = ant.Fields[Workshop]()
	Enrollments = ant.Fields[WorkshopEnrollment]()
)

type WorkshopDB struct {
	ant.Context
	Attendees   ant.Table[Attendee]
	Workshops   ant.Table[Workshop]
	Enrollments ant.Table[WorkshopEnrollment]
}

func TestManyToManyJoinModelSoftDelete(t *testing.T) {
	fixture.Each(t, func(t *testing.T, target testdb.Target) {
		db := fixture.Open[WorkshopDB](t, target)
		ctx := t.Context()
		require.NoError(t, db.EnsureCreated(ctx))

		ann := &Attendee{Name: "Ann"}
		goCourse := &Workshop{Title: "Go"}
		require.NoError(t, db.Attendees.Insert(ctx, ann))
		require.NoError(t, db.Workshops.Insert(ctx, goCourse))
		require.NoError(t, ant.Link(ctx, db, ann, &Attendees.Workshops, goCourse))

		workshops := func(t *testing.T) []string {
			t.Helper()

			got, err := db.Attendees.Include(&Attendees.Workshops).Find(ctx, ann.ID)
			require.NoError(t, err)

			titles := make([]string, len(got.Workshops))
			for i, w := range got.Workshops {
				titles[i] = w.Title
			}

			return titles
		}

		softDelete := func(t *testing.T) {
			t.Helper()

			n, err := db.Enrollments.Where(ant.Eq(&Enrollments.AttendeeID, ann.ID)).Delete(ctx)
			require.NoError(t, err)
			require.EqualValues(t, 1, n)
		}

		require.Equal(t, []string{"Go"}, workshops(t))

		softDelete(t)

		t.Run("Include skips the deleted join row on both sides", func(t *testing.T) {
			require.Empty(t, workshops(t))

			got, err := db.Workshops.Include(&Workshops.Attendees).Find(ctx, goCourse.ID)
			require.NoError(t, err)
			require.Empty(t, got.Attendees)

			limited, err := db.Attendees.Include(&Attendees.Workshops, func(q *ant.Query[Workshop]) *ant.Query[Workshop] {
				return q.OrderBy(&Workshops.Title).Limit(5)
			}).Find(ctx, ann.ID)
			require.NoError(t, err)
			require.Empty(t, limited.Workshops)
		})

		t.Run("Has skips the deleted join row", func(t *testing.T) {
			n, err := db.Attendees.Where(ant.Has(&Attendees.Workshops)).Count(ctx)
			require.NoError(t, err)
			require.EqualValues(t, 0, n)

			n, err = db.Attendees.Where(ant.Has(&Attendees.Workshops, ant.Eq(&Workshops.Title, "Go"))).Count(ctx)
			require.NoError(t, err)
			require.EqualValues(t, 0, n)
		})

		t.Run("Link restores the deleted join row", func(t *testing.T) {
			require.NoError(t, ant.Link(ctx, db, ann, &Attendees.Workshops, goCourse))
			require.Equal(t, []string{"Go"}, workshops(t))

			rows, err := db.Enrollments.IgnoreFilters().
				Where(ant.Eq(&Enrollments.AttendeeID, ann.ID)).
				All(ctx)
			require.NoError(t, err)
			require.Len(t, rows, 1, "the same join row is restored, not duplicated")
			require.False(t, rows[0].DeletedAt.Valid)

			// Repeating Link does nothing.
			require.NoError(t, ant.Link(ctx, db, ann, &Attendees.Workshops, goCourse))

			rows, err = db.Enrollments.IgnoreFilters().
				Where(ant.Eq(&Enrollments.AttendeeID, ann.ID)).
				All(ctx)
			require.NoError(t, err)
			require.Len(t, rows, 1)
		})

		t.Run("SyncLinks restores the deleted join row", func(t *testing.T) {
			softDelete(t)
			require.Empty(t, workshops(t))

			require.NoError(t, ant.SyncLinks(ctx, db, ann, &Attendees.Workshops, goCourse))
			require.Equal(t, []string{"Go"}, workshops(t))

			rows, err := db.Enrollments.IgnoreFilters().
				Where(ant.Eq(&Enrollments.AttendeeID, ann.ID)).
				All(ctx)
			require.NoError(t, err)
			require.Len(t, rows, 1)
		})

		t.Run("Toggle treats a deleted join row as unlinked", func(t *testing.T) {
			softDelete(t)
			require.Empty(t, workshops(t))

			require.NoError(t, ant.Toggle(ctx, db, ann, &Attendees.Workshops, goCourse))
			require.Equal(t, []string{"Go"}, workshops(t))
		})
	})
}

// A join model with a global filter: a hidden row does not link.
type CrewMembership struct {
	ant.Base
	MemberID int64
	TeamID   int64
	Active   bool
}

func (CrewMembership) Configure(b *ant.ModelBuilder[CrewMembership]) {
	b.Table("memberships")
	b.Filter("active", func(context.Context) ant.Cond {
		return ant.Eq(&CrewMemberships.Active, true)
	})
}

type CrewMember struct {
	ID    int64
	Name  string
	Teams []CrewTeam
}

func (CrewMember) Configure(b *ant.ModelBuilder[CrewMember]) {
	b.ManyToMany(&CrewMembers.Teams).
		Through("memberships").
		PivotColumns("member_id", "team_id")
}

type CrewTeam struct {
	ID   int64
	Name string
}

var (
	CrewMembers     = ant.Fields[CrewMember]()
	CrewTeams       = ant.Fields[CrewTeam]()
	CrewMemberships = ant.Fields[CrewMembership]()
)

type CrewDB struct {
	ant.Context
	CrewMembers     ant.Table[CrewMember]
	CrewTeams       ant.Table[CrewTeam]
	CrewMemberships ant.Table[CrewMembership]
}

func TestManyToManyJoinModelFilter(t *testing.T) {
	fixture.Each(t, func(t *testing.T, target testdb.Target) {
		db := fixture.Open[CrewDB](t, target)
		ctx := t.Context()
		require.NoError(t, db.EnsureCreated(ctx))

		member := &CrewMember{Name: "Mo"}
		red := &CrewTeam{Name: "Red"}
		blue := &CrewTeam{Name: "Blue"}
		require.NoError(t, db.CrewMembers.Insert(ctx, member))
		require.NoError(t, db.CrewTeams.Insert(ctx, red, blue))

		// Link writes the join model's fresh row, so set Active by hand.
		require.NoError(t, db.CrewMemberships.Insert(ctx,
			&CrewMembership{MemberID: member.ID, TeamID: red.ID, Active: true},
			&CrewMembership{MemberID: member.ID, TeamID: blue.ID},
		))

		t.Run("Include skips the filtered join row", func(t *testing.T) {
			got, err := db.CrewMembers.Include(&CrewMembers.Teams).Find(ctx, member.ID)
			require.NoError(t, err)
			require.Len(t, got.Teams, 1)
			require.Equal(t, "Red", got.Teams[0].Name)
		})

		t.Run("Has skips the filtered join row", func(t *testing.T) {
			n, err := db.CrewMembers.Where(ant.Has(&CrewMembers.Teams, ant.Eq(&CrewTeams.Name, "Blue"))).Count(ctx)
			require.NoError(t, err)
			require.EqualValues(t, 0, n)

			n, err = db.CrewMembers.Where(ant.Has(&CrewMembers.Teams, ant.Eq(&CrewTeams.Name, "Red"))).Count(ctx)
			require.NoError(t, err)
			require.EqualValues(t, 1, n)
		})

		t.Run("JoinMany skips the filtered join row", func(t *testing.T) {
			teams, err := db.CrewMembers.JoinMany(&CrewMembers.Teams).
				OrderBy(&CrewTeams.Name).
				Select(func(_ *CrewMember, tm *CrewTeam) string { return tm.Name }).
				All(ctx)
			require.NoError(t, err)
			require.Equal(t, []string{"Red"}, teams)
		})
	})
}

// HasManyThrough crosses a model in the middle. When the middle row is
// soft-deleted, its target rows are not related.
type Area struct {
	ID    int64
	Name  string
	Items []Item
}

func (Area) Configure(b *ant.ModelBuilder[Area]) {
	b.HasManyThrough(&Areas.Items, &Shoppers.AreaID, &Items.ShopperID)
}

type Shopper struct {
	ID        int64
	AreaID    int64
	Name      string
	DeletedAt ant.DeletedAt
}

type Item struct {
	ID        int64
	ShopperID int64
	Name      string
}

var (
	Areas    = ant.Fields[Area]()
	Shoppers = ant.Fields[Shopper]()
	Items    = ant.Fields[Item]()
)

type AreaDB struct {
	ant.Context
	Areas    ant.Table[Area]
	Shoppers ant.Table[Shopper]
	Items    ant.Table[Item]
}

func TestThroughMiddleModelSoftDelete(t *testing.T) {
	fixture.Each(t, func(t *testing.T, target testdb.Target) {
		db := fixture.Open[AreaDB](t, target)
		ctx := t.Context()
		require.NoError(t, db.EnsureCreated(ctx))

		area := &Area{Name: "North"}
		shopper := &Shopper{Name: "Sam"}
		require.NoError(t, db.Areas.Insert(ctx, area))
		shopper.AreaID = area.ID
		require.NoError(t, db.Shoppers.Insert(ctx, shopper))
		item := &Item{ShopperID: shopper.ID, Name: "Book"}
		require.NoError(t, db.Items.Insert(ctx, item))

		n, err := db.Shoppers.Where(ant.Eq(&Shoppers.ID, shopper.ID)).Delete(ctx)
		require.NoError(t, err)
		require.EqualValues(t, 1, n)

		got, err := db.Areas.Include(&Areas.Items).Find(ctx, area.ID)
		require.NoError(t, err)
		require.Empty(t, got.Items)

		n, err = db.Areas.Where(ant.Has(&Areas.Items)).Count(ctx)
		require.NoError(t, err)
		require.EqualValues(t, 0, n)

		n, err = db.Areas.Where(ant.Has(&Areas.Items, ant.Eq(&Items.Name, "Book"))).Count(ctx)
		require.NoError(t, err)
		require.EqualValues(t, 0, n)
	})
}
