-- Conversations of each business with each person, and their messages
-- (Phase 1, story 2). A message is identified by its WhatsApp id (wamid):
-- Meta may deliver it again, and it is kept once.

-- +goose Up
CREATE TABLE conversations (
  id              uuid PRIMARY KEY,
  organization_id uuid NOT NULL REFERENCES organizations (id),
  whatsapp_id     text NOT NULL,
  contact_phone   text NULL,
  contact_name    text NOT NULL DEFAULT '',
  last_message_at timestamptz NOT NULL,
  created_at      timestamptz NOT NULL,
  UNIQUE (organization_id, whatsapp_id)
);

CREATE INDEX conversations_recent ON conversations (organization_id, last_message_at DESC);

SELECT app_enable_tenant_rls('conversations');

CREATE TABLE conversation_messages (
  id              uuid PRIMARY KEY,
  organization_id uuid NOT NULL REFERENCES organizations (id),
  conversation_id uuid NOT NULL REFERENCES conversations (id),
  wamid           text NOT NULL,
  direction       text NOT NULL CHECK (direction IN ('in', 'out')),
  type            text NOT NULL,
  text            text NOT NULL DEFAULT '',
  sent_at         timestamptz NOT NULL,
  created_at      timestamptz NOT NULL,
  UNIQUE (organization_id, wamid)
);

CREATE INDEX conversation_messages_by_conversation ON conversation_messages (conversation_id, sent_at);

SELECT app_enable_tenant_rls('conversation_messages');

-- +goose Down
DROP TABLE conversation_messages;
DROP TABLE conversations;
