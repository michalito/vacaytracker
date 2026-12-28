-- ============================================
-- Migration: 002_vacation_years
--
-- What a user has left is no longer a number that approvals reduce and admins reset. It is computed
-- per vacation year, from the yearly days, the corrections and the days of the requests.
-- ============================================

-- The days a request takes, without those that the weekend policy excluded when it was made
CREATE TABLE vacation_days (
    request_id TEXT NOT NULL,
    day TEXT NOT NULL,
    PRIMARY KEY (request_id, day),
    FOREIGN KEY (request_id) REFERENCES vacation_requests(id) ON DELETE CASCADE
) WITHOUT ROWID;

-- Existing requests keep their number of days. Which days they are is only certain if the policy has not
-- changed since: the days that count under the current one come first. If it has changed, this is a guess
-- that keeps whole weeks together, because every week had the same days off: all Mondays, then all
-- Tuesdays and so on. A better guess is not worth it, since the old policy is not known.
WITH RECURSIVE dates (request_id, total_days, day, end_date) AS (
    SELECT id, total_days, start_date, end_date FROM vacation_requests
    UNION ALL
    SELECT request_id, total_days, date(day, '+1 day'), end_date FROM dates WHERE day < end_date
),
excluded (weekday) AS (
    SELECT policy.value
    FROM settings, json_each(settings.weekend_policy, '$.excludedDays') AS policy
    WHERE json_extract(settings.weekend_policy, '$.excludeWeekends')
),
ranked AS (
    SELECT request_id, total_days, day, row_number() OVER (
        PARTITION BY request_id
        ORDER BY CAST(strftime('%w', day) AS INTEGER) IN (SELECT weekday FROM excluded),
                 strftime('%u', day),
                 day
    ) AS position
    FROM dates
)
INSERT INTO vacation_days (request_id, day)
SELECT request_id, day FROM ranked WHERE position <= total_days;

ALTER TABLE vacation_requests DROP COLUMN total_days;

-- NULL means the company's default (settings.default_vacation_days)
ALTER TABLE users ADD COLUMN yearly_days INTEGER;

-- What admins added to a user's days, or took away. It counts in the vacation year of its day.
CREATE TABLE balance_corrections (
    user_id TEXT NOT NULL,
    day TEXT NOT NULL,
    days INTEGER NOT NULL,
    PRIMARY KEY (user_id, day),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) WITHOUT ROWID;

-- Everybody keeps the number of days they have left now, except that vacations in the next vacation
-- year no longer count against this one
WITH vacation_year (first_day, yearly_days) AS (
    SELECT date(:today, 'start of month',
                '-' || ((strftime('%m', :today) - vacation_reset_month + 12) % 12) || ' months'),
           default_vacation_days
    FROM settings
),
corrections AS (
    SELECT u.id AS user_id, u.vacation_balance - vacation_year.yearly_days + (
        SELECT COUNT(*)
        FROM vacation_requests r
        JOIN vacation_days d ON d.request_id = r.id
        WHERE r.user_id = u.id AND r.status = 'approved' AND d.day >= vacation_year.first_day
    ) AS days
    FROM users u, vacation_year
)
INSERT INTO balance_corrections (user_id, day, days)
SELECT user_id, :today, days FROM corrections WHERE days <> 0;

ALTER TABLE users DROP COLUMN vacation_balance;
