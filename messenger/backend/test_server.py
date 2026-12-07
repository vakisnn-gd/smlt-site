import http.client
import importlib.util
import sqlite3
import tempfile
import json
import secrets
import threading
import unittest
import urllib.error
import urllib.request
from pathlib import Path


SERVER_PATH = Path(__file__).with_name("server.py")
SPEC = importlib.util.spec_from_file_location("messenger_server_test_target", SERVER_PATH)
server = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(server)


class AccountRegistrationNicknameMigrationTests(unittest.TestCase):
    def setUp(self):
        self.tempdir = tempfile.TemporaryDirectory(prefix="messenger-account-test-")
        self.original_db = server.DB
        self.original_data_dir = server.DATA_DIR
        server.DATA_DIR = Path(self.tempdir.name)
        server.DB = server.DATA_DIR / "messages.sqlite3"
        with server.db_connection() as con:
            con.execute("""CREATE TABLE accounts (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                nickname TEXT NOT NULL, nickname_key TEXT NOT NULL UNIQUE,
                password_salt BLOB NOT NULL, password_hash BLOB NOT NULL,
                recovery_salt BLOB NOT NULL, recovery_hash BLOB NOT NULL,
                token_hash TEXT NOT NULL UNIQUE,
                avatar_id TEXT NOT NULL DEFAULT 'avatar1',
                color_id TEXT NOT NULL DEFAULT 'violet', created_at INTEGER NOT NULL)""")
            con.execute("""INSERT INTO accounts
                (nickname,nickname_key,password_salt,password_hash,recovery_salt,
                 recovery_hash,token_hash,created_at)
                VALUES('FirstNick','firstnick',x'00',x'00',x'00',x'00','account-token',1)""")
        server.db_init()

    def tearDown(self):
        server.DB = self.original_db
        server.DATA_DIR = self.original_data_dir
        self.tempdir.cleanup()

    def test_migration_preserves_legacy_current_nickname_and_is_idempotent(self):
        server.db_init()
        with server.db_connection() as con:
            columns = {row[1] for row in con.execute("PRAGMA table_info(accounts)")}
            self.assertIn("registered_nickname", columns)
            self.assertEqual(
                con.execute("SELECT registered_nickname FROM accounts WHERE id=1").fetchone()[0],
                "FirstNick",
            )

    def test_profile_update_does_not_change_public_registration_nickname(self):
        with server.db_connection() as con:
            con.execute("UPDATE accounts SET nickname='CurrentNick' WHERE id=1")
            con.execute("INSERT INTO rooms(code,owner_token,name) VALUES('room','owner','Room')")
            con.execute("""INSERT INTO messages
                (room,nickname,body,author_token) VALUES('room','CurrentNick','body','account-token')""")
            registered = con.execute("""SELECT a.registered_nickname FROM messages m
                LEFT JOIN accounts a ON a.token_hash=m.author_token WHERE m.room='room'""").fetchone()[0]
        self.assertEqual(registered, "FirstNick")


class FriendsAndNotificationsApiTests(unittest.TestCase):
    def setUp(self):
        self.tempdir = tempfile.TemporaryDirectory(prefix="messenger-social-test-")
        self.original_db = server.DB
        self.original_data_dir = server.DATA_DIR
        self.original_key = server.KEY
        server.DATA_DIR = Path(self.tempdir.name)
        server.DB = server.DATA_DIR / "messages.sqlite3"
        server.KEY = secrets.token_bytes(32)
        server.db_init()
        self.sessions = {}
        with server.db_connection() as con:
            for account_id, nickname in ((1, "FirstUser"), (2, "SecondUser")):
                identity = server.token_hash(f"identity-{account_id}")
                session = server.new_session_token()
                self.sessions[account_id] = session
                con.execute("""INSERT INTO accounts
                    (id,nickname,registered_nickname,nickname_key,password_salt,password_hash,
                     recovery_salt,recovery_hash,token_hash,avatar_id,color_id,created_at)
                    VALUES(?,?,?,?,?,?,?,?,?,?,?,?)""",
                    (account_id,nickname,nickname,server.nick_key(nickname),b"s",b"h",b"r",b"h",identity,"avatar1","violet",1))
                con.execute("INSERT INTO account_sessions(token_hash,account_id,expires_at,created_at) VALUES(?,?,?,?)",
                    (server.token_hash(session),account_id,server.now_ts()+3600,server.now_ts()))
            con.execute("INSERT INTO rooms(code,owner_token,name) VALUES(?,?,?)",("shared","owner","Shared room"))
            con.execute("INSERT INTO rooms(code,owner_token,name) VALUES(?,?,?)",("private-to-second","owner","Other room"))
            con.execute("INSERT INTO account_rooms(account_id,room,added_at) VALUES(1,'shared',1)")
            con.execute("INSERT INTO account_rooms(account_id,room,added_at) VALUES(2,'shared',1)")
            con.execute("INSERT INTO account_rooms(account_id,room,added_at) VALUES(2,'private-to-second',1)")
        self.httpd = server.ThreadingHTTPServer(("127.0.0.1", 0), server.Handler)
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()
        self.base = f"http://127.0.0.1:{self.httpd.server_port}"

    def tearDown(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=2)
        server.DB = self.original_db
        server.DATA_DIR = self.original_data_dir
        server.KEY = self.original_key
        self.tempdir.cleanup()

    def call(self, path, account_id=None, method="GET", payload=None):
        headers = {"Origin": "https://chat.smlt.lol"}
        if account_id:
            headers["Cookie"] = f"{server.SESSION_COOKIE}={self.sessions[account_id]}"
        data = json.dumps(payload).encode() if payload is not None else None
        if data is not None:
            headers["Content-Type"] = "application/json"
        request = urllib.request.Request(self.base + path, data=data, headers=headers, method=method)
        try:
            response = urllib.request.urlopen(request, timeout=5)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            return response.code, json.loads(response.read())

    def test_friend_request_requires_acceptance_and_creates_mutual_friendship(self):
        status, result = self.call("/api/friends/requests", 1, "POST", {"nickname": "SecondUser"})
        self.assertEqual(status, 201)
        self.assertEqual(result["status"], "pending")
        status, duplicate = self.call("/api/friends/requests", 1, "POST", {"nickname": "SecondUser"})
        self.assertEqual(status, 409)
        status, inbox = self.call("/api/friends", 2)
        self.assertEqual(status, 200)
        self.assertEqual(inbox["incoming"][0]["nickname"], "FirstUser")
        status, _ = self.call(f"/api/friends/requests/{inbox['incoming'][0]['id']}", 2, "POST", {"action": "accept"})
        self.assertEqual(status, 200)
        status, friends = self.call("/api/friends", 1)
        self.assertEqual(status, 200)
        self.assertEqual([friend["nickname"] for friend in friends["friends"]], ["SecondUser"])

    def test_friend_api_requires_account_session(self):
        status, _ = self.call("/api/friends")
        self.assertEqual(status, 401)
        status, _ = self.call("/api/notifications?baseline=1")
        self.assertEqual(status, 401)
        status, _ = self.call("/api/friends/requests", method="POST", payload={"nickname": "SecondUser"})
        self.assertEqual(status, 401)

    def test_notifications_only_include_new_messages_in_account_rooms(self):
        status, baseline = self.call("/api/notifications?baseline=1", 1)
        self.assertEqual(status, 200)
        own = server.token_hash("identity-1")
        other = server.token_hash("identity-2")
        with server.db_connection() as con:
            con.execute("INSERT INTO messages(room,nickname,body,author_token) VALUES(?,?,?,?)",
                ("shared", "SecondUser", server.encrypt_body("hello"), other))
            con.execute("INSERT INTO messages(room,nickname,body,author_token) VALUES(?,?,?,?)",
                ("shared", "FirstUser", server.encrypt_body("my own message"), own))
            con.execute("INSERT INTO messages(room,nickname,body,author_token) VALUES(?,?,?,?)",
                ("private-to-second", "SecondUser", server.encrypt_body("not in your room"), other))
        status, result = self.call(f"/api/notifications?after={baseline['cursor']}", 1)
        self.assertEqual(status, 200)
        self.assertEqual(len(result["notifications"]), 1)
        self.assertEqual(result["notifications"][0]["body"], "hello")
        self.assertEqual(result["notifications"][0]["room"], "shared")


if __name__ == "__main__":
    unittest.main()


class GachaRarityAndScoreTests(unittest.TestCase):
    def test_pack_drop_odds_boundaries_are_weighted_and_cover_all_types(self):
        expected = {0: "common", 7499: "common", 7500: "rare", 9199: "rare",
                    9200: "epic", 9799: "epic", 9800: "legendary", 9969: "legendary",
                    9970: "mythic", 9999: "mythic"}
        self.assertEqual({roll: server.gacha_pack_rarity(roll) for roll in expected}, expected)
        self.assertEqual(sum(weight for _rarity, weight in server.GACHA_PACK_ODDS), 10000)

    def test_card_score_tracks_rank_and_holo_duplicates_diminish(self):
        expected = {1: 10000, 2: 3800, 10: 3000, 11: 1300, 35: 1000, 36: 380,
                    100: 300, 101: 130, 260: 100, 261: 38, 640: 30, 641: 13, 1862: 10}
        self.assertEqual({rank: server.gacha_card_points(rank, 1862) for rank in expected}, expected)
        catalog = {7: {"card_points": 100}}
        rows = [(7, "rare", 0, 2), (7, "rare", 1, 1)]
        self.assertEqual(server.gacha_collection_score(rows, catalog), 383)
        self.assertEqual(server.gacha_collection_score([(7, "rare", 1, 1)], catalog), 300)

    def test_pack_rarity_sets_minimum_card_tier(self):
        levels = [{"id": rank, "placement": rank} for rank in range(1, 700)]
        for pack_rarity, limit in (("common", 699), ("rare", 260), ("epic", 100), ("legendary", 35), ("mythic", 10)):
            pool = server.gacha_pack_pool(levels, pack_rarity)
            self.assertTrue(pool)
            self.assertLessEqual(max(item["placement"] for item in pool), limit)


class GachaPacksApiTests(unittest.TestCase):
    def setUp(self):
        self.tempdir = tempfile.TemporaryDirectory(prefix="messenger-gacha-test-")
        self.original_db = server.DB
        self.original_data_dir = server.DATA_DIR
        self.original_key = server.KEY
        self.original_fetch_levels = server.fetch_gacha_levels
        self.original_protocol = server.Handler.protocol_version
        server.DATA_DIR = Path(self.tempdir.name)
        server.DB = server.DATA_DIR / "messages.sqlite3"
        server.KEY = secrets.token_bytes(32)
        server.Handler.protocol_version = "HTTP/1.1"
        server.fetch_gacha_levels = lambda: [
            {"id": level_id, "name": f"Level {level_id}", "placement": level_id,
             "points": "", "holder": "Tester", "verification_url": "", "ingame_id": 0}
            for level_id in range(1, 8)
        ]
        server.db_init()
        self.session = server.new_session_token()
        with server.db_connection() as con:
            identity = server.token_hash("gacha-test-account")
            con.execute("""INSERT INTO accounts
                (id,nickname,registered_nickname,nickname_key,password_salt,password_hash,
                 recovery_salt,recovery_hash,token_hash,avatar_id,color_id,created_at)
                VALUES(1,'GachaUser','GachaUser','gachauser',x'00',x'00',x'00',x'00',?, 'avatar1','violet',1)""",
                (identity,))
            con.execute("INSERT INTO account_sessions(token_hash,account_id,expires_at,created_at) VALUES(?,?,?,?)",
                (server.token_hash(self.session), 1, server.now_ts() + 3600, server.now_ts()))
        self.httpd = server.ThreadingHTTPServer(("127.0.0.1", 0), server.Handler)
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()
        self.port = self.httpd.server_port
        self.headers = {
            "Host": "chat.smlt.lol",
            "Origin": "https://smlt.lol",
            "Cookie": f"{server.SESSION_COOKIE}={self.session}",
            "Content-Type": "application/json",
        }

    def tearDown(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=2)
        server.DB = self.original_db
        server.DATA_DIR = self.original_data_dir
        server.KEY = self.original_key
        server.fetch_gacha_levels = self.original_fetch_levels
        server.Handler.protocol_version = self.original_protocol
        self.tempdir.cleanup()

    def call(self, method, path, body=None, authenticated=True, extra_headers=None):
        headers = dict(self.headers if authenticated else {"Host": "chat.smlt.lol", "Origin": "https://smlt.lol"})
        if extra_headers:
            headers.update(extra_headers)
        conn = http.client.HTTPConnection("127.0.0.1", self.port, timeout=5)
        conn.request(method, path, body=body, headers=headers)
        response = conn.getresponse()
        result = json.loads(response.read())
        conn.close()
        return response.status, result

    def test_state_initial_pack_is_saved_and_not_regenerated_on_refresh(self):
        status, first = self.call("GET", "/api/gacha/state")
        self.assertEqual(status, 200)
        self.assertEqual(first["bank"]["packs"], 1)
        self.assertEqual(len(first["packs_inventory"]), 1)
        self.assertIn(first["packs_inventory"][0]["rarity"], {"common", "rare", "epic", "legendary", "mythic"})
        status, second = self.call("GET", "/api/gacha/state")
        self.assertEqual(status, 200)
        self.assertEqual(second["bank"]["packs"], 1)
        self.assertEqual(second["packs_inventory"], first["packs_inventory"])
        with server.db_connection() as con:
            row = con.execute("SELECT packs,next_pack_at FROM gacha_pack_bank WHERE account_id=1").fetchone()
        self.assertEqual(row[0], 1)
        self.assertEqual(row[1], first["bank"]["next_pack_at"])

    def test_favorites_are_account_scoped_and_reflected_in_state(self):
        status, result = self.call("POST", "/api/gacha/favorites", body=json.dumps({"level_id": 3, "favorite": True}))
        self.assertEqual(status, 200)
        self.assertEqual(result["favorite_ids"], [3])
        status, state = self.call("GET", "/api/gacha/state")
        self.assertEqual(status, 200)
        self.assertEqual(state["favorite_ids"], [3])
        other_session = server.new_session_token()
        with server.db_connection() as con:
            con.execute("""INSERT INTO accounts
                (id,nickname,registered_nickname,nickname_key,password_salt,password_hash,
                 recovery_salt,recovery_hash,token_hash,avatar_id,color_id,created_at)
                VALUES(2,'OtherUser','OtherUser','otheruser',x'00',x'00',x'00',x'00',?, 'avatar1','violet',1)""",
                (server.token_hash("other-account"),))
            con.execute("INSERT INTO account_sessions(token_hash,account_id,expires_at,created_at) VALUES(?,?,?,?)",
                (server.token_hash(other_session), 2, server.now_ts() + 3600, server.now_ts()))
        status, other_state = self.call("GET", "/api/gacha/state", extra_headers={"Cookie": f"{server.SESSION_COOKIE}={other_session}"})
        self.assertEqual(status, 200)
        self.assertEqual(other_state["favorite_ids"], [])
        status, result = self.call("POST", "/api/gacha/favorites", body=json.dumps({"level_id": 3, "favorite": False}))
        self.assertEqual(status, 200)
        self.assertEqual(result["favorite_ids"], [])

    def test_favorites_reject_invalid_or_unauthenticated_changes(self):
        status, _ = self.call("POST", "/api/gacha/favorites", body=json.dumps({"level_id": True, "favorite": True}))
        self.assertEqual(status, 400)
        status, _ = self.call("POST", "/api/gacha/favorites", body=json.dumps({"level_id": 3, "favorite": True}), authenticated=False)
        self.assertEqual(status, 401)

    def test_open_consumes_body_and_keeps_http_connection_synchronized(self):
        conn = http.client.HTTPConnection("127.0.0.1", self.port, timeout=5)
        conn.request("POST", "/api/gacha/open", body="{}", headers=self.headers)
        opened = conn.getresponse()
        opened_payload = json.loads(opened.read())
        self.assertEqual(opened.status, 201)
        self.assertEqual(len(opened_payload["pack"]), server.GACHA_CARDS_PER_PACK)
        self.assertIn(opened_payload["pack_rarity"], {"common", "rare", "epic", "legendary", "mythic"})
        self.assertTrue(all(card["card_points"] > 0 for card in opened_payload["pack"]))
        limit = server.GACHA_PACK_LEVEL_LIMITS[opened_payload["pack_rarity"]]
        if limit is not None:
            self.assertTrue(all(card["level"]["placement"] <= limit for card in opened_payload["pack"]))
        conn.request("GET", "/api/gacha/state", headers=self.headers)
        state = conn.getresponse()
        state_payload = json.loads(state.read())
        self.assertEqual(state.status, 200)
        self.assertEqual(state_payload["bank"]["packs"], 0)
        self.assertEqual(state_payload["packs_inventory"], [])
        self.assertEqual(state_payload["total_cards"], server.GACHA_CARDS_PER_PACK)
        self.assertGreater(state_payload["score"], 0)
        conn.close()

    def test_unauthenticated_open_does_not_fetch_catalog(self):
        fetch_calls = []
        original = server.fetch_gacha_levels
        server.fetch_gacha_levels = lambda: fetch_calls.append(True) or []
        try:
            status, _ = self.call("POST", "/api/gacha/open", body="{}", authenticated=False)
        finally:
            server.fetch_gacha_levels = original
        self.assertEqual(status, 401)
        self.assertEqual(fetch_calls, [])

    def test_pack_bank_accrual_caps_at_ten(self):
        self.assertEqual(server.reconcile_gacha_bank(2, 1000, 2200), (5, 2800))
        self.assertEqual(server.reconcile_gacha_bank(9, 1000, 1600), (10, 0))
        self.assertEqual(server.reconcile_gacha_bank(10, 1000, 1600), (10, 0))
