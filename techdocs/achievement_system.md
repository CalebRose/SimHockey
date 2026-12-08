# Achievements

This document goes over the proposed achievement system for SimSN. Achievements are accolades that can be earned for users during their career and time at SimSN. It's to indicate what they've achieved from victories in games to participation in forums and chat.

## Achievement Structure

```
export interface Achievement {
id: string;
userId: string;
createdAt: Timestamp;
title: string;
league: string;
teamId: number;
seasonId: number;
description: string;
achievementTypeID: number;
oneTime: boolean;
}
```

This is the proposed structure for the Achievement interface that each achievement document will appear as. There is also a CSV in the /TechDocs directory which includes a full list of all the current achievements.

## Earning Achievements

Some achievements can be earned through using the site and through simulation results. For some achievements that can be earned through specific actions like revoking a scholarship, creating a custom croot, and posting on the forums. Because of this, I think it's important that a reusable function be built where we can intake the achievement type and earn it to the specific user as is.

### Regarding AI teams

Teams that are not owned by a coach cannot earn an achievement. Any team that has the following coach cannot earn an achievement: "", "AI", "ai". Any username that is "", or "AI", or "ai" cannot earn an achievement either.

### League Specific Achievements

Some of these achievements will be attained after specific merits such as playing specific opponents or making it to certain milestones in the post season. For these achievements, we will need to create a reusable function in golang. Don't worry about that, I will likely copy+paste this file into the respective code repository for exactly that.

### Confirming that users cannot earn the same achievement twice.

We will need to keep record of all of the different types of achievements that can be achieved within a json file within the \_constants directory. the achievements listed here will be by achievementTypeID, and will indicate how often the achievement can be aquired. Additionally, the `oneTime` property can be used to indicate whether an achievement can be earned or repeated.

So, basically, if an achievement has `oneTime` === true, or has a seasonId > 0, there cannot be a repeated earned achievement.

### Where we can see achievements

Achievements can be viewed on the profile page. There's an existing part of the profile page right now specifically for achievements. A user's achievements can be viewed in that section specifically. Additionally, a user vieweing their own profile can select whether an achievement they have earned can be shown/hidden on the profile page. Additionally, users can select up to 3 achievements they want to have shown next to their username on forum posts. Pretty cool, huh?

## Current Go implementation

Achievement types are embedded from `data/achievementTypesList.json`. The Firebase
award service writes to `users/{uid}/achievements/{id}` using create-only writes.
One-time IDs are the type ID; seasonal IDs are `typeID-seasonID`. Duplicate
calls do not overwrite existing awards. Repeatable awards without a season
require an event ID, whose hash is used in the document ID. Batch calls validate all inputs first,
then write each award individually; on an error, retrying is safe.

College game processing awards national champions, conference tournament and
invitational champions, Frozen Four participants, ten-goal margins, and wins
over TuscanSota to the coach recorded on the game (excluding preseason). At the
end of the regular season, conference champions are selected by conference
points, total goals, head-to-head wins and goals, common-opponent wins and goals,
then a coin flip. A coin-flip winner is persisted in the standings.
Achievement awards also create an idempotent system notification in Firestore.
Errors are logged; `ImportPreviousAchievementsForAllUsers` can retry those
awards for completed prior-season games and backfill both conference champion
flags. It returns errors for records or recipients that could not be processed.
It does not run automatically and requires the new standings column to have
been migrated. It excludes the current season.

The live professional championship award goes to the human owner, GM, scout,
coach and marketing staff at the time the finals series is clinched. Historical
professional staff are not reconstructed from current team rosters.

Expensive Ice (120) is awarded to the human professional staff for a signing or
accepted extension with average annual base salary strictly above $12 million.
Journeyman (52) counts distinct teams in completed-season standings bearing the
same coach name; a standings record is a proxy and does not prove a full-season
tenure. No Place Like Home (62) requires at least one home and one road game,
all home wins, all road losses, and the same human coach on every non-neutral
regular-season game. Unfinished games disqualify the team until they are complete.
Both college season achievements are checked at the regular-season boundary and
in the historical backfill. Historical Expensive Ice awards are not inferred
from current staff.

Achievement 68 is awarded to the human coach of the #1 SimCHL team when a
weekly submission poll is saved. The initial poll generated from preseason
rankings is excluded. The award is one-time and sends the standard Firebase
achievement notification.

Development-U (36) awards the preceding college season's standings coach when
a player from that team is selected in the first round. Enrolled players use
their team at draft time; graduates use their recorded college team. If an
enrolled player transfers before the draft, the new team receives credit.
Debts to Pay (130) goes to the cutting SimPHL team's human staff when an active
contract paying at least $10 million in current-year base salary is actually
cut. Placement on waivers alone does not qualify.

At postseason migration, Top of the Class (39) uses the same composite-score
ordering as the recruiting profile reset and awards the human recruiters among
the first 20 profiles. NHL Elite (32) checks the current SimPHL roster for a
45+ overall player, excluding affiliates, free agents and waived players, and
awards the team's human staff.

SimPHL Journeyman (53) counts distinct teams associated with a human username
in professional standings. The standings coach/owner name is only a proxy for
full-season front-office tenure; other historical staff cannot be inferred.
The historical backfill also checks this achievement. Because older standings
can incorrectly label international teams as SimPHL, both professional
achievements use current team league membership as a conservative filter;
teams no longer in SimPHL may therefore be omitted from historical results.
New season standings retain the team's actual league and snapshot the college
coach or, professionally, the human coach (falling back to the owner).

The college and professional Rebuilder awards (58 and 59) require standings
with results for each of the previous three seasons and no national playoff
appearance in any of them. To avoid interpreting missing postseason data as a
miss, each prior season must also have evidence of a complete playoff field:
16 college teams in completed national tournament games or eight professional
teams in completed non-international playoff series. College conference
tournaments, invitationals and the Toilet Bowl do not count as national
playoffs. College awards use the first playoff game's recorded coach, or the
season standings coach when that snapshot is empty; an AI snapshot is not
replaced. New Round of 16 games snapshot the participating coaches. The
historical backfill can award college Rebuilder using these
records, but does not infer historical professional staff. Live professional
Rebuilder awards go to the current human staff.

Postseason achievement failures are logged and do not stop migration. Since
recruiting profiles are reset afterward, a failed Top of the Class award cannot
necessarily be reconstructed; current rosters and professional staff likewise
cannot reliably reconstruct earlier seasons.

Other hockey achievements are not yet implemented. Other game-based backfills
skip empty and AI coach snapshots rather than attributing a result to a later
coach.
