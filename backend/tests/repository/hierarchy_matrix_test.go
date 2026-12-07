package repository_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// hierarchyFixture builds, on the real tables, national > region R > district D > facility F and
// national > region R2 > facility F2, a user at each level, and one of every scoped record at F and F2.
const hierarchyFixture = `
CREATE TEMP TABLE t50_ids(name text PRIMARY KEY, id bigint);
WITH root AS (SELECT id FROM organisation_unit_hierrachy WHERE parent_id IS NULL ORDER BY id LIMIT 1),
r AS (INSERT INTO organisation_unit_hierrachy(org_unit_uid,org_unit_name,hierarchy_level,parent_id,created_by) SELECT 'T50R','T50 Region',2,id,'t50' FROM root RETURNING id),
r2 AS (INSERT INTO organisation_unit_hierrachy(org_unit_uid,org_unit_name,hierarchy_level,parent_id,created_by) SELECT 'T50R2','T50 Region 2',2,id,'t50' FROM root RETURNING id),
d AS (INSERT INTO organisation_unit_hierrachy(org_unit_uid,org_unit_name,hierarchy_level,parent_id,created_by) SELECT 'T50D','T50 District',3,id,'t50' FROM r RETURNING id),
f AS (INSERT INTO organisation_unit_hierrachy(org_unit_uid,org_unit_name,hierarchy_level,parent_id,created_by) SELECT 'T50F','T50 Facility',6,id,'t50' FROM d RETURNING id),
f2 AS (INSERT INTO organisation_unit_hierrachy(org_unit_uid,org_unit_name,hierarchy_level,parent_id,created_by) SELECT 'T50F2','T50 Facility 2',6,id,'t50' FROM r2 RETURNING id)
INSERT INTO t50_ids SELECT 'root', id FROM root UNION ALL SELECT 'R', id FROM r UNION ALL SELECT 'R2', id FROM r2
 UNION ALL SELECT 'D', id FROM d UNION ALL SELECT 'F', id FROM f UNION ALL SELECT 'F2', id FROM f2;
-- One role holding every privilege, so each user's reach comes only from where it is assigned.
INSERT INTO role(role_code,role_name,min_level,max_level,created_by) VALUES('T50_ALL','T50 All',1,7,'t50');
INSERT INTO role_privilege(role_id,privilege_id,effective_start_date,created_by)
 SELECT (SELECT id FROM role WHERE role_code='T50_ALL'), id, CURRENT_TIMESTAMP - interval '1 day', 't50' FROM privilege;
INSERT INTO "user"(username,password_hash,email,status,created_by)
 SELECT 't50-'||n, 'x', 't50-'||n||'@example.com', 'active', 't50' FROM unnest(ARRAY['national','region','district','facility','other','none','staffF','staffF2']) n;
INSERT INTO t50_ids SELECT username, id FROM "user" WHERE username LIKE 't50-%';
INSERT INTO user_role(user_id,role_id,organisation_unit_id,effective_start_date,is_primary,assigned_by)
 SELECT u.id, (SELECT id FROM role WHERE role_code='T50_ALL'), unit.id, CURRENT_TIMESTAMP - interval '1 day', TRUE, 't50'
 FROM (VALUES ('t50-national','root'),('t50-region','R'),('t50-district','D'),('t50-facility','F'),('t50-other','F2')) AS a(username, unit_name)
 JOIN t50_ids u ON u.name = a.username JOIN t50_ids unit ON unit.name = a.unit_name;
INSERT INTO user_organization(user_id,organisation_unit_id,is_primary,created_by)
 SELECT u.id, unit.id, TRUE, 't50' FROM (VALUES ('t50-staffF','F'),('t50-staffF2','F2')) AS a(username, unit_name)
 JOIN t50_ids u ON u.name = a.username JOIN t50_ids unit ON unit.name = a.unit_name;
-- Records owned by F and F2.
INSERT INTO scheme(scheme_code,name,scheme_type,organisation_unit_id) SELECT 'T50S'||name, 'T50 scheme '||name, 'FACILITY', id FROM t50_ids WHERE name IN ('F','F2');
INSERT INTO policy(policy_code,name,scheme_id,effective_date,created_by) SELECT 'T50P'||substr(scheme_code,5), 'T50 package', id, CURRENT_DATE - 30, 't50' FROM scheme WHERE scheme_code LIKE 'T50S%';
INSERT INTO provider(organisation_unit_id,provider_code,provider_type,accreditation_status,status,created_by) SELECT id, 'T50V'||name, 'HEALTH_FACILITY', 'ACCREDITED', 'ACTIVE', 't50' FROM t50_ids WHERE name IN ('F','F2');
INSERT INTO member(number,first_name,last_name,date_of_birth,status,created_by,organisation_unit_id) SELECT 'T50M'||name, 'T50', name, '1990-01-01', 'active', 't50', id FROM t50_ids WHERE name IN ('F','F2');
INSERT INTO policy_member(member_id,effective_date,status,policy_id,created_by,organisation_unit_id,is_principal)
 SELECT m.id, CURRENT_DATE - 10, 'active', p.id, 't50', m.organisation_unit_id, TRUE FROM member m JOIN policy p ON p.policy_code = 'T50P'||substr(m.number,5) WHERE m.number LIKE 'T50M%';
INSERT INTO service_encounter(encounter_number,policy_member_id,provider_id,encounter_type,encounter_date,created_by,organisation_unit_id)
 SELECT 'T50E'||substr(m.number,5), pm.id, v.id, 'OUTPATIENT', CURRENT_DATE, 't50', m.organisation_unit_id
 FROM member m JOIN policy_member pm ON pm.member_id = m.id JOIN provider v ON v.provider_code = 'T50V'||substr(m.number,5) WHERE m.number LIKE 'T50M%';
INSERT INTO "group"(group_number,group_name,group_type_id,status,created_by,organisation_unit_id) SELECT 'T50G'||name, 'T50 group', (SELECT min(id) FROM group_type), 'active', 't50', id FROM t50_ids WHERE name IN ('F','F2');
INSERT INTO group_member(group_id,member_id,join_date,created_by) SELECT g.id, m.id, CURRENT_DATE, 't50' FROM "group" g JOIN member m ON m.number = 'T50M'||substr(g.group_number,5) WHERE g.group_number LIKE 'T50G%';
INSERT INTO organization(code,name,type_id,created_by,organisation_unit_id) SELECT 'T50O'||name, 'T50 organisation', (SELECT min(id) FROM organisation_type), 't50', id FROM t50_ids WHERE name IN ('F','F2');
`

// Task 50: what a user at each level of the tree can list, read, write and delete, and by-ID (IDOR) attempts.
func TestHierarchyAccessMatrix(t *testing.T) {
	if os.Getenv("CBHI_INTEGRATION_TESTS") != "1" {
		t.Skip("set CBHI_INTEGRATION_TESTS=1 and DATABASE_URL")
	}
	ctx := context.Background()
	db, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, hierarchyFixture); err != nil {
		t.Fatal(err)
	}
	id := func(query string, args ...any) int64 {
		var value int64
		if err := tx.QueryRow(ctx, query, args...).Scan(&value); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return value
	}
	user := func(name string) int64 { return id(`SELECT id FROM t50_ids WHERE name = $1`, "t50-"+name) }
	type records struct {
		member, enrolment, encounter, groupMember, organisation int64
		memberNumber, groupNumber, orgCode                      string
		staff                                                   pgtype.UUID
	}
	at := func(unit string) records {
		r := records{memberNumber: "T50M" + unit, groupNumber: "T50G" + unit, orgCode: "T50O" + unit}
		r.member = id(`SELECT id FROM member WHERE number = $1`, r.memberNumber)
		r.enrolment = id(`SELECT id FROM policy_member WHERE member_id = $1`, r.member)
		r.encounter = id(`SELECT id FROM service_encounter WHERE encounter_number = $1`, "T50E"+unit)
		r.groupMember = id(`SELECT id FROM group_member WHERE member_id = $1`, r.member)
		r.organisation = id(`SELECT id FROM organization WHERE code = $1`, r.orgCode)
		if err := tx.QueryRow(ctx, `SELECT uuid FROM "user" WHERE username = $1`, "t50-staff"+unit).Scan(&r.staff); err != nil {
			t.Fatal(err)
		}
		return r
	}
	units := map[string]records{"F": at("F"), "F2": at("F2")}

	members := repository.NewMemberRepository(tx)
	groups := repository.NewGroupRepository(tx)
	organisations := repository.NewOrganisationRepository(tx)
	// Who reaches F and F2: reads and writes both flow down from where a role is assigned.
	for _, tc := range []struct {
		user  string
		reach []string
	}{
		{"national", []string{"F", "F2"}}, {"region", []string{"F"}}, {"district", []string{"F"}},
		{"facility", []string{"F"}}, {"other", []string{"F2"}}, {"none", nil},
	} {
		t.Run(tc.user, func(t *testing.T) {
			uid := user(tc.user)
			found, err := members.Search(ctx, repository.MemberSearchFilters{UserID: uid})
			if err != nil {
				t.Fatal(err)
			}
			listedGroups, err := groups.List(ctx, uid)
			if err != nil {
				t.Fatal(err)
			}
			listedOrgs, _, err := organisations.ListPage(ctx, uid, 1, 100_000)
			if err != nil {
				t.Fatal(err)
			}
			users, err := organisations.AccessibleUserIDs(ctx, uid)
			if err != nil {
				t.Fatal(err)
			}
			for name, r := range units {
				want := slices.Contains(tc.reach, name)
				check := func(what string, got bool) {
					t.Helper()
					if got != want {
						t.Errorf("%s at %s: got %v, want %v", what, name, got, want)
					}
				}
				check("member listed", slices.ContainsFunc(found, func(m model.Member) bool { return m.ID == r.member }))
				check("group listed", slices.ContainsFunc(listedGroups, func(g model.Group) bool { return g.GroupNumber == r.groupNumber }))
				check("organisation listed", slices.ContainsFunc(listedOrgs, func(o model.Organisation) bool { return o.Code == r.orgCode }))
				check("staff user listed", users[id(`SELECT id FROM "user" WHERE uuid = $1`, r.staff)])
				// By-ID reads and writes, as the route middleware calls them.
				for _, scope := range [][]string{{"MEMBER_VIEW"}, {"MEMBER_UPDATE"}} {
					allowed, err := members.CanAccessMember(model.WithScopePrivileges(ctx, scope), uid, r.member, "")
					if err != nil {
						t.Fatal(err)
					}
					check("member by id with "+scope[0], allowed)
				}
				allowed, err := members.CanAccessMember(ctx, uid, 0, r.memberNumber)
				check("member by number", err == nil && allowed)
				allowed, err = members.CanAccessEncounter(ctx, uid, r.encounter)
				check("encounter by id", err == nil && allowed)
				allowed, err = groups.CanAccessGroup(ctx, uid, r.groupNumber)
				check("group by number", err == nil && allowed)
				allowed, err = organisations.CanAccessUser(ctx, uid, r.staff)
				check("staff user by uuid", err == nil && allowed)
				// Deletes, each in a savepoint that is rolled back.
				for resource, key := range map[string]any{"members": r.member, "policy-members": r.enrolment, "encounters": r.encounter,
					"groups": id(`SELECT id FROM "group" WHERE group_number = $1`, r.groupNumber), "group-members": r.groupMember,
					"organisations": r.organisation, "users": r.staff} {
					sub, err := tx.Begin(ctx)
					if err != nil {
						t.Fatal(err)
					}
					err = repository.NewSoftDeleteRepository(sub).Delete(ctx, resource, key, uid)
					if err != nil && !errors.Is(err, repository.ErrDeleteNotFound) {
						t.Fatalf("delete %s: %v", resource, err)
					}
					check("delete "+resource, err == nil)
					_ = sub.Rollback(ctx)
				}
			}
		})
	}
}

// Opt-in PostgreSQL test on the real tables, rolled back: new members and organisations take the creator's primary unit.
func TestNewRecordsTakeTheCreatorsUnit(t *testing.T) {
	if os.Getenv("CBHI_INTEGRATION_TESTS") != "1" {
		t.Skip("set CBHI_INTEGRATION_TESTS=1 and DATABASE_URL")
	}
	ctx := context.Background()
	db, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var unit, typeID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM organisation_unit_hierrachy WHERE hierarchy_level = 6 ORDER BY id LIMIT 1`).Scan(&unit); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT min(id) FROM organisation_type`).Scan(&typeID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `WITH creator AS (INSERT INTO "user"(username,password_hash,email,status,created_by) VALUES('t-creator','x','t-creator@example.com','active','test') RETURNING id)
 INSERT INTO user_organization(user_id,organisation_unit_id,is_primary,created_by) SELECT id, $1, TRUE, 'test' FROM creator`, unit); err != nil {
		t.Fatal(err)
	}
	country, code := "Uganda", "RESIDENTIAL"
	member, err := repository.NewMemberRepository(tx).Register(ctx, &model.MemberRegistration{
		Member:  model.Member{Number: "T-CREATOR-1", FirstName: "New", LastName: "Member", DateOfBirth: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Status: "active", CreatedBy: "t-creator"},
		Address: model.MemberAddress{Country: &country, AddressTypeCode: code, Status: "active", EffectiveStartDate: time.Now()},
	})
	if err != nil {
		t.Fatalf("register member: %v", err)
	}
	var memberUnit int64
	if err := tx.QueryRow(ctx, `SELECT organisation_unit_id FROM member WHERE id = $1`, member.ID).Scan(&memberUnit); err != nil || memberUnit != unit {
		t.Fatalf("member unit = %d (%v), want %d", memberUnit, err, unit)
	}
	org, err := repository.NewOrganisationRepository(tx).Create(ctx, &model.Organisation{Code: "T-ORG-1", Name: "New organisation", TypeID: typeID, CreatedBy: "t-creator"})
	if err != nil {
		t.Fatalf("create organisation: %v", err)
	}
	if org.OrganisationUnitID == nil || *org.OrganisationUnitID != unit {
		t.Fatalf("organisation unit = %v, want %d", org.OrganisationUnitID, unit)
	}
}
