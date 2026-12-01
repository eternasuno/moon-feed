# Moonfeed core business rules (core phase)
#
# Glossary
#   Feed: a subscription the user adds; it has one source and one output RSS
#   Channel info: title, description, link, language and image of the output RSS; maintained by the user
#   Source: where a feed's items come from; core phase supports only an upstream RSS URL
#   Upstream item: an item read from the source; kept only as a job parameter, never stored on its own
#   Dedup key: lowercase hex SHA-256 of the full upstream link + "\x00" + title + "\x00" + body, with no normalization. Body is content, or description when content is empty.
#   N: retention count; a global default that each feed may override
#   Tracked items: the first N distinct dedup keys, in upstream list order, of the latest successful fetch
#   Job: one scheduled processing of a tracked item; carries the upstream item fetched when the job was created, never changed afterwards
#   Output item: a processing result, at most one per tracked item; status "processed", "filtered" or "failed"
#   Successful fetch: the upstream returns 200 and parses into at least one item; anything else is a failed fetch
#   Script interface: in the core phase scripts may only use ctx.log and ctx.feed
#   Item fields: title, link, description, content, author, categories, pubDate; all writable
#     pubDate is pre-filled with the upstream publication time (RFC 3339), empty when missing or unparsable
#
# Not in the core phase: ctx.fetch / ctx.extract / ctx.html.select / ctx.llm, LLM usage and limits,
# log page, execution records, scheduled cleanup

Feature: Moonfeed core business

  Rule: Managing feeds

    Scenario: Read channel info from the upstream
      Given the user entered a source URL in the new or edit feed form
      When the user clicks "Read from upstream"
      Then the response only fills the form's title, description, link, language and image
      And existing jobs and output items stay unchanged

    Scenario: Add a feed
      When the user saves a new feed
      Then the system fetches the source once, only to check that a successful fetch is possible, and creates no jobs
      And after the check passes the feed is saved with a fixed output RSS URL
      And its next fetch time is set to now, so the scheduler performs the first fetch through the normal flow

    Scenario: Add a feed whose upstream is unreachable
      Given fetching the source fails
      When the user saves a new feed
      Then saving is rejected and the reason is shown

    Scenario: Edit a feed
      When the user edits the channel info or the source
      Then the output RSS channel uses what the user entered, and fetching never overwrites it
      And changing the source does not change the channel info; the next fetch uses the new source
      And the user may click "Read from upstream" to refill the channel info
      And the output RSS URL does not change

    Scenario: Delete a feed
      When the user deletes a feed
      Then all of its tracked items, jobs and output items are deleted, and the output RSS URL returns 404

  Rule: Fetching

    Scenario: Fetch on interval
      Given the feed's fetch interval is 60 minutes
      When 60 minutes (plus random jitter) have passed since the last fetch
      Then the system fetches the full content with a plain GET without cache validators
      And only one fetch per feed runs at a time
      And after a restart fetching resumes from the previously scheduled next fetch time

    Scenario Outline: A failed fetch only records the error
      When <case>
      Then the error is recorded and shown in the feed list
      And tracked items, jobs and output items stay unchanged

      Examples:
        | case                                   |
        | the network fails                      |
        | the upstream returns a non-200 status  |
        | the content cannot be parsed           |
        | it parses but contains no items        |

    Scenario: A successful fetch updates the tracked items in one commit
      Given N = 3
      And the upstream returns A B B C D in that order, with publication times in the reverse order
      When the fetch succeeds
      Then the tracked items are A B C (list order, the duplicate B counted once, publication time ignored)
      And one commit performs all of the following:
        | 1 | delete tracked items outside the new set, together with their jobs and output items              |
        | 2 | record the list position of every tracked item                                                  |
        | 3 | for each tracked item with no job and either no output item or a "failed" one, create a job      |
      And the feed's previous fetch error is cleared
      And if the commit fails nothing changes, and the next fetch starts over

    Scenario Outline: Dispatch rule
      Given tracked item X currently has <output item> and no job
      When a fetch succeeds
      Then <result>

      Examples:
        | output item              | result                                    |
        | no output item           | a job is created with this fetch's item   |
        | a "failed" output item   | a job is created with this fetch's item   |
        | a "processed" output item | no job is created                        |
        | a "filtered" output item | no job is created                         |

    Scenario: An existing job is neither duplicated nor modified
      Given a job for X was created with its original upstream publication date
      When a successful fetch returns X with the same dedup key and a different GUID and upstream publication date
      Then X still has only the original job
      When that job runs with an empty script and commits
      Then the output item keeps the original upstream publication date

    Scenario: Changing N
      When the user changes N
      Then the next successful fetch uses the new N

  Rule: Running jobs

    Scenario: A job runs with the current script
      When a worker claims a job
      Then it runs the feed's script as it is at that moment; an empty script returns the job's item unchanged
      And saving a script neither creates nor changes jobs
      And saving a new script while a job runs does not affect that run

    Scenario Outline: Execution result
      When the script <ending>
      Then the result status is <status>

      Examples:
        | ending                                                                  | status    |
        | returns a valid item                                                    | processed |
        | returns nil                                                             | filtered  |
        | fails (error, runtime error, resource limit, invalid return value)      | failed    |

    Scenario Outline: Return value validation
      When process returns <value>
      Then the result is <status>

      Examples:
        | value                                                 | status                                   |
        | the item it received, unchanged                       | processed                                |
        | { title = "A" }                                       | processed, every other field empty       |
        | { title = "A", pubDate = "2026-12-01T08:00:00Z" }     | processed                                |
        | the string "skip"                                     | failed: must return an item or nil       |
        | { title = "A", foo = 1 }                              | failed: unknown field                    |
        | { title = 1 }                                         | failed: wrong field type                 |
        | { title = "A", pubDate = "yesterday" }                | failed: invalid pubDate                  |
        | { link = "https://example.com/a" }                    | failed: title and description both empty |

    Scenario: Committing a result
      When a job finishes
      Then one commit checks that this job still exists, writes the result and deletes the job
      And if the job no longer exists (the item left the tracked items or the feed was deleted) the result is discarded
      And a failed result stores the job's upstream item and this run's error, and is not retried

    Scenario: Writing the output item
      When a job that still exists commits a result
      Then if a "failed" output item exists and this result also failed, update its content and error in place, keeping its id and creation time
      And otherwise delete the existing output item (if any) and create a new output item from this result
      And a "filtered" output item stores the job's upstream item

    Scenario: An old job finishes after its item came back
      Given job J1 for X is running
      And X left the tracked items and came back, and job J2 was created with new upstream data
      When J1 returns a result
      Then the J1 result is discarded and X still has only job J2
      When J2 commits successfully
      Then X's output item comes from J2 and has a new GUID

    Scenario: Saving a script with a syntax error
      When the user saves a script with a syntax error
      Then saving is rejected and the location of the syntax error is shown

    Scenario: Saving a script without process
      When the user saves a non-empty script that does not define process
      Then saving is rejected with a message that process is missing

    Scenario: Clearing the script
      When the user saves an empty script
      Then the script is cleared
      When a worker later claims an existing job
      Then it returns that job's item unchanged

    Scenario: Concurrency
      Given two feeds have three pending jobs in total and the default concurrency is 2
      When two jobs have started and neither has finished
      Then the third job keeps waiting
      When one of them finishes
      Then the third job can start

    Scenario: Restart
      Given E has a "failed" output item and its rerun job is running
      When the service restarts
      Then every job created before the restart whose result was not committed runs again, including E's job
      And E's previous failed output item stays in the RSS until the new result commits

  Rule: Admin UI

    Scenario: Status is derived from output items, jobs and fetch state
      Given the feed's last fetch timed out and tracked item B has a "failed" output item
      When the next fetch succeeds and B is still tracked
      Then the feed list clears the fetch error and still shows the failed-item marker
      And B shows "processing"
      And a failed item without a job shows its latest error and "waiting for the next fetch"

  Rule: Trial run

    Scenario: Trial-run a draft script
      When the user clicks "Trial run" in the editor
      Then the system fetches the source ad hoc, takes the first 3 items in list order and runs the draft on each
      And each result is shown as soon as it finishes, with a before/after comparison, logs and errors
      And no job or output item is created, the draft is not saved, and scheduled fetching is unaffected
      And if the ad hoc fetch fails, the fetch error is shown

  Rule: Output RSS

    Scenario: Render the output RSS
      Given the tracked items are processed A, failed B, filtered C, D with only a job, and failed E with a rerun job
      When a reader requests the output RSS URL
      Then RSS 2.0 is returned without login, and the channel uses the feed's channel info
      And it contains only A, B and E, ordered by their list position in the latest successful fetch
      And the description of B and E starts with a processing-failure notice and the latest error (added only when rendering)
      And each entry's guid is its output item id (isPermaLink="false")
      And pubDate is the output item's pubDate field, or the output item's creation time when that field is empty
      And items without a script, items returned unchanged and failed items carry the upstream pubDate, so the upstream time is the default
