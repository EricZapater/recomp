-- 17. Suport multi-proveïdor IA (Gemini + Cloudflare Workers AI)
ALTER TABLE user_settings
    ADD COLUMN IF NOT EXISTS ai_mode VARCHAR(20) NOT NULL DEFAULT 'dual';

ALTER TABLE chat_messages
    ADD COLUMN IF NOT EXISTS provider VARCHAR(32);
