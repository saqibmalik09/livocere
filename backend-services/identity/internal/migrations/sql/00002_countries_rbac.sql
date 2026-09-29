-- +goose Up
-- Countries, roles/permissions, and the verification/reset code store.
--
-- Optimization rules kept from 00001:
--   * narrowest correct type (SMALLINT country/role/permission ids, not BIGINT)
--   * every index backs a named query; composite PKs double as the access path
--   * no index on a column a query never filters by
--   * reference data (countries, roles, permissions) is small and cached
--     in-process, so reads never touch these tables on the hot path

-- ─── countries ───────────────────────────────────────────────────────────────
-- id is the ISO 3166-1 numeric code: stable, external, never renumbered, and
-- SMALLINT so users.country_id costs 2 bytes instead of 8.
-- Lookups we support: by id (PK) | by iso2 ('PK') | by phone_code (92).
-- phone_code is NOT unique — +1 covers US, CA and much of the Caribbean.
CREATE TABLE countries (
    id         SMALLINT PRIMARY KEY,
    iso2       CHAR(2)  NOT NULL,
    iso3       CHAR(3)  NOT NULL,
    name       TEXT     NOT NULL,
    phone_code SMALLINT NOT NULL,
    allowed    BOOLEAN  NOT NULL DEFAULT TRUE,
    sort_order SMALLINT NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX countries_iso2_key  ON countries (iso2);
CREATE INDEX        countries_phone_code ON countries (phone_code);
CREATE INDEX        countries_allowed    ON countries (name) WHERE allowed;

-- users gains the FK plus verification timestamps.
-- users.country (CHAR(2)) STAYS: the ban/geo check on every login reads it
-- without joining countries. country_id is the join key for display.
ALTER TABLE users
    ADD COLUMN country_id        SMALLINT REFERENCES countries (id),
    ADD COLUMN email_verified_at TIMESTAMPTZ,
    ADD COLUMN phone_verified_at TIMESTAMPTZ;

-- Avatar lives on the profile, not the auth row: it is read on profile screens
-- and never on the login path.
ALTER TABLE profiles ADD COLUMN avatar_url TEXT;

-- ─── permissions: what an account may DO. The real access unit. ──────────────
CREATE TABLE permissions (
    id       SMALLINT PRIMARY KEY,
    slug     TEXT     NOT NULL, -- 'live.host', 'agency.manage_hosts'
    name     TEXT     NOT NULL,
    category TEXT     NOT NULL  -- grouping for the dashboard UI only
);
CREATE UNIQUE INDEX permissions_slug_key ON permissions (slug);

-- ─── roles: a LABEL that bundles permissions. Never hardcoded in code. ───────
-- scope says where the role means anything: platform-wide, inside one live
-- room, inside one agency, or across one country.
CREATE TABLE roles (
    id         SMALLINT PRIMARY KEY,
    slug       TEXT     NOT NULL, -- 'user','host','agency_admin','country_head'
    name       TEXT     NOT NULL,
    scope      SMALLINT NOT NULL DEFAULT 1, -- 1 global · 2 live_room · 3 agency · 4 country
    is_system  BOOLEAN  NOT NULL DEFAULT FALSE, -- system roles cannot be deleted
    sort_order SMALLINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX roles_slug_key ON roles (slug);

CREATE TABLE role_permissions (
    role_id       SMALLINT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    permission_id SMALLINT NOT NULL REFERENCES permissions (id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

-- ─── user_roles: a user holds a role, optionally inside one scope target ─────
-- (user 7, role host, scope live_room 123) · (user 7, role agency_admin, agency 9)
-- PK ordering puts user_id first because "what does this user hold" is the
-- request-time query; the second index answers "who holds X in this agency".
CREATE TABLE user_roles (
    user_id    BIGINT   NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id    SMALLINT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    scope_type SMALLINT NOT NULL DEFAULT 1, -- 1 global · 2 live_room · 3 agency · 4 country
    scope_id   BIGINT   NOT NULL DEFAULT 0, -- 0 = entire platform
    granted_by BIGINT,
    granted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ,                 -- NULL = permanent
    PRIMARY KEY (user_id, role_id, scope_type, scope_id)
);
CREATE INDEX user_roles_by_scope ON user_roles (scope_type, scope_id, role_id);

-- ─── user_permissions: grant/deny ONE permission to ONE user ────────────────
-- Lets you give a single account an ability without inventing a role for it.
-- allow=false is an explicit DENY and beats any role that grants it.
CREATE TABLE user_permissions (
    user_id       BIGINT   NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    permission_id SMALLINT NOT NULL REFERENCES permissions (id) ON DELETE CASCADE,
    scope_type    SMALLINT NOT NULL DEFAULT 1,
    scope_id      BIGINT   NOT NULL DEFAULT 0,
    allow         BOOLEAN  NOT NULL DEFAULT TRUE,
    granted_by    BIGINT,
    granted_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at    TIMESTAMPTZ,
    PRIMARY KEY (user_id, permission_id, scope_type, scope_id)
);

-- ─── auth_codes: email verify + password reset OTPs ─────────────────────────
-- Only sha256(code) is stored, so a database leak cannot be replayed as a
-- password reset. Partial index means verification scans live codes only.
CREATE TABLE auth_codes (
    id         BIGINT PRIMARY KEY,
    user_id    BIGINT   NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose    SMALLINT NOT NULL, -- 1 email_verify · 2 password_reset · 3 login_otp
    channel    SMALLINT NOT NULL, -- 1 email · 2 sms
    sent_to    TEXT     NOT NULL,
    code_hash  BYTEA    NOT NULL,
    attempts   SMALLINT NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX auth_codes_live ON auth_codes (user_id, purpose, id DESC) WHERE used_at IS NULL;

-- ─── reference data ─────────────────────────────────────────────────────────

INSERT INTO permissions (id, slug, name, category) VALUES
    (1,  'account.edit_profile',      'Edit own profile',            'account'),
    (2,  'account.delete',            'Delete own account',          'account'),
    (3,  'account.verified_badge',    'Show verified badge',         'account'),
    (10, 'feed.post_video',           'Post videos',                 'feed'),
    (11, 'feed.post_text',            'Post text',                   'feed'),
    (12, 'feed.comment',              'Comment',                     'feed'),
    (13, 'feed.duet',                 'Duet and stitch',             'feed'),
    (14, 'feed.upload_long',          'Upload long videos',          'feed'),
    (20, 'live.go_live',              'Start a live stream',         'live'),
    (21, 'live.host',                 'Host a live room',            'live'),
    (22, 'live.co_host',              'Join as co-host',             'live'),
    (23, 'live.moderate',             'Moderate a live room',        'live'),
    (24, 'live.kick_viewer',          'Kick viewers',                'live'),
    (25, 'live.mute_viewer',          'Mute viewers',                'live'),
    (26, 'live.pin_comment',          'Pin comments',                'live'),
    (27, 'live.end_any',              'End any live room',           'live'),
    (28, 'live.pk_battle',            'Start PK battles',            'live'),
    (30, 'agency.view_hosts',         'View agency hosts',           'agency'),
    (31, 'agency.manage_hosts',       'Add and edit agency hosts',   'agency'),
    (32, 'agency.invite_host',        'Invite hosts',                'agency'),
    (33, 'agency.remove_host',        'Remove hosts',                'agency'),
    (34, 'agency.view_earnings',      'View agency earnings',        'agency'),
    (35, 'agency.request_payout',     'Request agency payout',       'agency'),
    (36, 'agency.set_targets',        'Set host targets',            'agency'),
    (40, 'mod.review_reports',        'Review reports',              'moderation'),
    (41, 'mod.remove_content',        'Remove content',              'moderation'),
    (42, 'mod.ban_user',              'Ban accounts',                'moderation'),
    (43, 'mod.ban_device',            'Ban devices',                 'moderation'),
    (44, 'mod.shadowban',             'Limit reach of an account',   'moderation'),
    (45, 'mod.view_user_detail',      'View account detail',         'moderation'),
    (50, 'finance.view_ledger',       'View the ledger',             'finance'),
    (51, 'finance.adjust_wallet',     'Adjust a wallet',             'finance'),
    (52, 'finance.approve_payout',    'Approve payouts',             'finance'),
    (53, 'finance.manage_packages',   'Manage coin packages',        'finance'),
    (54, 'finance.manage_gifts',      'Manage the gift catalog',     'finance'),
    (60, 'admin.view_dashboard',      'Open the dashboard',          'admin'),
    (61, 'admin.manage_roles',        'Create and edit roles',       'admin'),
    (62, 'admin.assign_roles',        'Assign roles to accounts',    'admin'),
    (63, 'admin.manage_permissions',  'Grant permissions directly',  'admin'),
    (64, 'admin.manage_settings',     'Edit app settings',           'admin'),
    (65, 'admin.manage_countries',    'Allow or block countries',    'admin'),
    (66, 'admin.view_audit_log',      'Read the audit log',          'admin'),
    (67, 'admin.manage_users',        'Manage accounts',             'admin'),
    (70, 'country.view_stats',        'View country statistics',     'country'),
    (71, 'country.manage_agencies',   'Manage agencies in country',  'country')
ON CONFLICT (id) DO NOTHING;

INSERT INTO roles (id, slug, name, scope, is_system, sort_order) VALUES
    (1, 'user',         'User',         1, TRUE, 10),
    (2, 'host',         'Host',         1, TRUE, 20),
    (3, 'live_mod',     'Live Moderator', 2, TRUE, 30),
    (4, 'agency',       'Agency',       3, TRUE, 40),
    (5, 'agency_admin', 'Agency Admin', 3, TRUE, 50),
    (6, 'moderator',    'Moderator',    1, TRUE, 60),
    (7, 'country_head', 'Country Head', 4, TRUE, 70),
    (8, 'finance',      'Finance',      1, TRUE, 80),
    (9, 'admin',        'Admin',        1, TRUE, 90),
    (10,'superadmin',   'Administrator',  1, TRUE, 100)
ON CONFLICT (id) DO NOTHING;

-- role → permissions
--
-- The UNION is wrapped in a subselect because ON CONFLICT attaches to the
-- INSERT, not to the last branch of a set operation; without the wrapper the
-- statement is ambiguous to the parser.
INSERT INTO role_permissions (role_id, permission_id)
SELECT role_id, permission_id FROM (
SELECT 1 AS role_id, id AS permission_id FROM permissions WHERE slug IN
    ('account.edit_profile','account.delete','feed.post_video','feed.post_text',
     'feed.comment','feed.duet')
UNION ALL SELECT 2, id FROM permissions WHERE slug IN
    ('account.edit_profile','account.delete','feed.post_video','feed.post_text',
     'feed.comment','feed.duet','feed.upload_long','live.go_live','live.host',
     'live.co_host','live.kick_viewer','live.mute_viewer','live.pin_comment','live.pk_battle')
UNION ALL SELECT 3, id FROM permissions WHERE slug IN
    ('live.moderate','live.kick_viewer','live.mute_viewer','live.pin_comment')
UNION ALL SELECT 4, id FROM permissions WHERE slug IN
    ('agency.view_hosts','agency.view_earnings')
UNION ALL SELECT 5, id FROM permissions WHERE slug IN
    ('agency.view_hosts','agency.manage_hosts','agency.invite_host','agency.remove_host',
     'agency.view_earnings','agency.request_payout','agency.set_targets')
UNION ALL SELECT 6, id FROM permissions WHERE slug IN
    ('mod.review_reports','mod.remove_content','mod.ban_user','mod.ban_device',
     'mod.shadowban','mod.view_user_detail','live.end_any','live.moderate')
UNION ALL SELECT 7, id FROM permissions WHERE slug IN
    ('country.view_stats','country.manage_agencies','agency.view_hosts',
     'agency.view_earnings','mod.review_reports','mod.view_user_detail')
UNION ALL SELECT 8, id FROM permissions WHERE slug IN
    ('finance.view_ledger','finance.adjust_wallet','finance.approve_payout',
     'finance.manage_packages','finance.manage_gifts','admin.view_dashboard')
UNION ALL SELECT 9, id FROM permissions WHERE slug IN
    ('admin.view_dashboard','admin.assign_roles','admin.manage_settings',
     'admin.manage_countries','admin.view_audit_log','admin.manage_users',
     'mod.review_reports','mod.remove_content','mod.ban_user','mod.ban_device',
     'mod.view_user_detail','live.end_any','finance.view_ledger')
UNION ALL SELECT 10, id FROM permissions
) AS seed
ON CONFLICT DO NOTHING;

INSERT INTO app_settings (key, value) VALUES
    ('auth.default_role_slug',        '"user"'),
    ('auth.code_ttl_minutes',         '15'),
    ('auth.code_resend_seconds',      '60'),
    ('auth.code_max_attempts',        '5'),
    ('auth.email_verification_required', 'false')
ON CONFLICT (key) DO NOTHING;

-- ISO 3166-1: numeric id, alpha-2, alpha-3, name, E.164 country calling code.
INSERT INTO countries (id, iso2, iso3, name, phone_code) VALUES
(4,'AF','AFG','Afghanistan',93),(8,'AL','ALB','Albania',355),(12,'DZ','DZA','Algeria',213),
(16,'AS','ASM','American Samoa',1),(20,'AD','AND','Andorra',376),(24,'AO','AGO','Angola',244),
(660,'AI','AIA','Anguilla',1),(28,'AG','ATG','Antigua and Barbuda',1),(32,'AR','ARG','Argentina',54),
(51,'AM','ARM','Armenia',374),(533,'AW','ABW','Aruba',297),(36,'AU','AUS','Australia',61),
(40,'AT','AUT','Austria',43),(31,'AZ','AZE','Azerbaijan',994),(44,'BS','BHS','Bahamas',1),
(48,'BH','BHR','Bahrain',973),(50,'BD','BGD','Bangladesh',880),(52,'BB','BRB','Barbados',1),
(112,'BY','BLR','Belarus',375),(56,'BE','BEL','Belgium',32),(84,'BZ','BLZ','Belize',501),
(204,'BJ','BEN','Benin',229),(60,'BM','BMU','Bermuda',1),(64,'BT','BTN','Bhutan',975),
(68,'BO','BOL','Bolivia',591),(535,'BQ','BES','Bonaire',599),(70,'BA','BIH','Bosnia and Herzegovina',387),
(72,'BW','BWA','Botswana',267),(76,'BR','BRA','Brazil',55),(86,'IO','IOT','British Indian Ocean Territory',246),
(92,'VG','VGB','British Virgin Islands',1),(96,'BN','BRN','Brunei',673),(100,'BG','BGR','Bulgaria',359),
(854,'BF','BFA','Burkina Faso',226),(108,'BI','BDI','Burundi',257),(132,'CV','CPV','Cabo Verde',238),
(116,'KH','KHM','Cambodia',855),(120,'CM','CMR','Cameroon',237),(124,'CA','CAN','Canada',1),
(136,'KY','CYM','Cayman Islands',1),(140,'CF','CAF','Central African Republic',236),(148,'TD','TCD','Chad',235),
(152,'CL','CHL','Chile',56),(156,'CN','CHN','China',86),(162,'CX','CXR','Christmas Island',61),
(166,'CC','CCK','Cocos (Keeling) Islands',61),(170,'CO','COL','Colombia',57),(174,'KM','COM','Comoros',269),
(178,'CG','COG','Congo',242),(180,'CD','COD','Congo (DRC)',243),(184,'CK','COK','Cook Islands',682),
(188,'CR','CRI','Costa Rica',506),(384,'CI','CIV','Cote d Ivoire',225),(191,'HR','HRV','Croatia',385),
(192,'CU','CUB','Cuba',53),(531,'CW','CUW','Curacao',599),(196,'CY','CYP','Cyprus',357),
(203,'CZ','CZE','Czechia',420),(208,'DK','DNK','Denmark',45),(262,'DJ','DJI','Djibouti',253),
(212,'DM','DMA','Dominica',1),(214,'DO','DOM','Dominican Republic',1),(218,'EC','ECU','Ecuador',593),
(818,'EG','EGY','Egypt',20),(222,'SV','SLV','El Salvador',503),(226,'GQ','GNQ','Equatorial Guinea',240),
(232,'ER','ERI','Eritrea',291),(233,'EE','EST','Estonia',372),(748,'SZ','SWZ','Eswatini',268),
(231,'ET','ETH','Ethiopia',251),(234,'FO','FRO','Faroe Islands',298),(242,'FJ','FJI','Fiji',679),
(246,'FI','FIN','Finland',358),(250,'FR','FRA','France',33),(254,'GF','GUF','French Guiana',594),
(258,'PF','PYF','French Polynesia',689),(266,'GA','GAB','Gabon',241),(270,'GM','GMB','Gambia',220),
(268,'GE','GEO','Georgia',995),(276,'DE','DEU','Germany',49),(288,'GH','GHA','Ghana',233),
(292,'GI','GIB','Gibraltar',350),(300,'GR','GRC','Greece',30),(304,'GL','GRL','Greenland',299),
(308,'GD','GRD','Grenada',1),(312,'GP','GLP','Guadeloupe',590),(316,'GU','GUM','Guam',1),
(320,'GT','GTM','Guatemala',502),(831,'GG','GGY','Guernsey',44),(324,'GN','GIN','Guinea',224),
(624,'GW','GNB','Guinea-Bissau',245),(328,'GY','GUY','Guyana',592),(332,'HT','HTI','Haiti',509),
(336,'VA','VAT','Holy See',39),(340,'HN','HND','Honduras',504),(344,'HK','HKG','Hong Kong',852),
(348,'HU','HUN','Hungary',36),(352,'IS','ISL','Iceland',354),(356,'IN','IND','India',91),
(360,'ID','IDN','Indonesia',62),(364,'IR','IRN','Iran',98),(368,'IQ','IRQ','Iraq',964),
(372,'IE','IRL','Ireland',353),(833,'IM','IMN','Isle of Man',44),(376,'IL','ISR','Israel',972),
(380,'IT','ITA','Italy',39),(388,'JM','JAM','Jamaica',1),(392,'JP','JPN','Japan',81),
(832,'JE','JEY','Jersey',44),(400,'JO','JOR','Jordan',962),(398,'KZ','KAZ','Kazakhstan',7),
(404,'KE','KEN','Kenya',254),(296,'KI','KIR','Kiribati',686),(408,'KP','PRK','North Korea',850),
(410,'KR','KOR','South Korea',82),(414,'KW','KWT','Kuwait',965),(417,'KG','KGZ','Kyrgyzstan',996),
(418,'LA','LAO','Laos',856),(428,'LV','LVA','Latvia',371),(422,'LB','LBN','Lebanon',961),
(426,'LS','LSO','Lesotho',266),(430,'LR','LBR','Liberia',231),(434,'LY','LBY','Libya',218),
(438,'LI','LIE','Liechtenstein',423),(440,'LT','LTU','Lithuania',370),(442,'LU','LUX','Luxembourg',352),
(446,'MO','MAC','Macao',853),(450,'MG','MDG','Madagascar',261),(454,'MW','MWI','Malawi',265),
(458,'MY','MYS','Malaysia',60),(462,'MV','MDV','Maldives',960),(466,'ML','MLI','Mali',223),
(470,'MT','MLT','Malta',356),(584,'MH','MHL','Marshall Islands',692),(474,'MQ','MTQ','Martinique',596),
(478,'MR','MRT','Mauritania',222),(480,'MU','MUS','Mauritius',230),(175,'YT','MYT','Mayotte',262),
(484,'MX','MEX','Mexico',52),(583,'FM','FSM','Micronesia',691),(498,'MD','MDA','Moldova',373),
(492,'MC','MCO','Monaco',377),(496,'MN','MNG','Mongolia',976),(499,'ME','MNE','Montenegro',382),
(500,'MS','MSR','Montserrat',1),(504,'MA','MAR','Morocco',212),(508,'MZ','MOZ','Mozambique',258),
(104,'MM','MMR','Myanmar',95),(516,'NA','NAM','Namibia',264),(520,'NR','NRU','Nauru',674),
(524,'NP','NPL','Nepal',977),(528,'NL','NLD','Netherlands',31),(540,'NC','NCL','New Caledonia',687),
(554,'NZ','NZL','New Zealand',64),(558,'NI','NIC','Nicaragua',505),(562,'NE','NER','Niger',227),
(566,'NG','NGA','Nigeria',234),(570,'NU','NIU','Niue',683),(574,'NF','NFK','Norfolk Island',672),
(807,'MK','MKD','North Macedonia',389),(580,'MP','MNP','Northern Mariana Islands',1),(578,'NO','NOR','Norway',47),
(512,'OM','OMN','Oman',968),(586,'PK','PAK','Pakistan',92),(585,'PW','PLW','Palau',680),
(275,'PS','PSE','Palestine',970),(591,'PA','PAN','Panama',507),(598,'PG','PNG','Papua New Guinea',675),
(600,'PY','PRY','Paraguay',595),(604,'PE','PER','Peru',51),(608,'PH','PHL','Philippines',63),
(616,'PL','POL','Poland',48),(620,'PT','PRT','Portugal',351),(630,'PR','PRI','Puerto Rico',1),
(634,'QA','QAT','Qatar',974),(638,'RE','REU','Reunion',262),(642,'RO','ROU','Romania',40),
(643,'RU','RUS','Russia',7),(646,'RW','RWA','Rwanda',250),(652,'BL','BLM','Saint Barthelemy',590),
(654,'SH','SHN','Saint Helena',290),(659,'KN','KNA','Saint Kitts and Nevis',1),(662,'LC','LCA','Saint Lucia',1),
(663,'MF','MAF','Saint Martin',590),(666,'PM','SPM','Saint Pierre and Miquelon',508),
(670,'VC','VCT','Saint Vincent and the Grenadines',1),(882,'WS','WSM','Samoa',685),
(674,'SM','SMR','San Marino',378),(678,'ST','STP','Sao Tome and Principe',239),
(682,'SA','SAU','Saudi Arabia',966),(686,'SN','SEN','Senegal',221),(688,'RS','SRB','Serbia',381),
(690,'SC','SYC','Seychelles',248),(694,'SL','SLE','Sierra Leone',232),(702,'SG','SGP','Singapore',65),
(534,'SX','SXM','Sint Maarten',1),(703,'SK','SVK','Slovakia',421),(705,'SI','SVN','Slovenia',386),
(90,'SB','SLB','Solomon Islands',677),(706,'SO','SOM','Somalia',252),(710,'ZA','ZAF','South Africa',27),
(728,'SS','SSD','South Sudan',211),(724,'ES','ESP','Spain',34),(144,'LK','LKA','Sri Lanka',94),
(729,'SD','SDN','Sudan',249),(740,'SR','SUR','Suriname',597),(744,'SJ','SJM','Svalbard and Jan Mayen',47),
(752,'SE','SWE','Sweden',46),(756,'CH','CHE','Switzerland',41),(760,'SY','SYR','Syria',963),
(158,'TW','TWN','Taiwan',886),(762,'TJ','TJK','Tajikistan',992),(834,'TZ','TZA','Tanzania',255),
(764,'TH','THA','Thailand',66),(626,'TL','TLS','Timor-Leste',670),(768,'TG','TGO','Togo',228),
(772,'TK','TKL','Tokelau',690),(776,'TO','TON','Tonga',676),(780,'TT','TTO','Trinidad and Tobago',1),
(788,'TN','TUN','Tunisia',216),(792,'TR','TUR','Turkiye',90),(795,'TM','TKM','Turkmenistan',993),
(796,'TC','TCA','Turks and Caicos Islands',1),(798,'TV','TUV','Tuvalu',688),(800,'UG','UGA','Uganda',256),
(804,'UA','UKR','Ukraine',380),(784,'AE','ARE','United Arab Emirates',971),(826,'GB','GBR','United Kingdom',44),
(840,'US','USA','United States',1),(850,'VI','VIR','U.S. Virgin Islands',1),(858,'UY','URY','Uruguay',598),
(860,'UZ','UZB','Uzbekistan',998),(548,'VU','VUT','Vanuatu',678),(862,'VE','VEN','Venezuela',58),
(704,'VN','VNM','Vietnam',84),(876,'WF','WLF','Wallis and Futuna',681),(732,'EH','ESH','Western Sahara',212),
(887,'YE','YEM','Yemen',967),(894,'ZM','ZMB','Zambia',260),(716,'ZW','ZWE','Zimbabwe',263),
(248,'AX','ALA','Aland Islands',358)
ON CONFLICT (id) DO NOTHING;

-- Backfill country_id for accounts created before this migration.
UPDATE users u SET country_id = c.id
FROM countries c
WHERE u.country IS NOT NULL AND u.country_id IS NULL AND c.iso2 = u.country;

-- Every existing account gets the default role.
INSERT INTO user_roles (user_id, role_id, scope_type, scope_id)
SELECT id, 1, 1, 0 FROM users
ON CONFLICT DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS auth_codes;
DROP TABLE IF EXISTS user_permissions;
DROP TABLE IF EXISTS user_roles;
DROP TABLE IF EXISTS role_permissions;
DROP TABLE IF EXISTS roles;
DROP TABLE IF EXISTS permissions;
ALTER TABLE users
    DROP COLUMN IF EXISTS country_id,
    DROP COLUMN IF EXISTS email_verified_at,
    DROP COLUMN IF EXISTS phone_verified_at;
ALTER TABLE profiles DROP COLUMN IF EXISTS avatar_url;
DROP TABLE IF EXISTS countries;
DELETE FROM app_settings WHERE key IN (
    'auth.default_role_slug','auth.code_ttl_minutes','auth.code_resend_seconds',
    'auth.code_max_attempts','auth.email_verification_required');
