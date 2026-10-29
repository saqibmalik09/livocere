-- +goose Up

-- Tops up the countries reference table to full ISO 3166-1 coverage.
--
-- 00002_countries_rbac.sql seeded 241 of the 249 official entries. The 8
-- gaps below are all near-zero-population territories (none is a populous
-- nation — Bangladesh, in particular, was already present as id 50/'BD').
-- Numeric ids are each territory's real ISO 3166-1 numeric code, so there is
-- no collision risk with any future real-country insert.
--
-- AQ/HM dial 672: the same Australian-external-territory satellite code this
-- table already gives Norfolk Island (NF, id 574) — there is no dedicated
-- ITU code for either, and 0 would be a fake "real" code a phone-code lookup
-- could collide on.
--
-- Kosovo (XK) has no official ISO 3166-1 numeric assignment. It is kept here
-- because the Android dial-code picker (DialCountries.kt) already offers it
-- (dial +383) — removing it there would regress a working picker entry, and
-- leaving it unlisted here would make it the one DialCountries entry with no
-- matching countries row. id 983 is picked from ISO's user-assigned numeric
-- block (900-999), which real country codes will never use.
INSERT INTO countries (id, iso2, iso3, name, phone_code) VALUES
    (10,  'AQ', 'ATA', 'Antarctica',                                  672),
    (74,  'BV', 'BVT', 'Bouvet Island',                               47),
    (238, 'FK', 'FLK', 'Falkland Islands (Malvinas)',                 500),
    (239, 'GS', 'SGS', 'South Georgia and the South Sandwich Islands', 500),
    (334, 'HM', 'HMD', 'Heard Island and McDonald Islands',           672),
    (612, 'PN', 'PCN', 'Pitcairn',                                    64),
    (260, 'TF', 'ATF', 'French Southern Territories',                 262),
    (581, 'UM', 'UMI', 'United States Minor Outlying Islands',        1),
    (983, 'XK', 'XKX', 'Kosovo',                                      383)
ON CONFLICT (id) DO NOTHING;

-- +goose Down

DELETE FROM countries WHERE id IN (10, 74, 238, 239, 334, 612, 260, 581, 983);
