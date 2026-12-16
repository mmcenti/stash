export type GiftStatus = 'idea' | 'bought' | 'wrapped';

export type TrackerMember = { id: string; name: string };

export type TrackerGift = {
  id: string;
  recipient_id: string;
  title: string;
  url: string;
  store: string;
  order_number: string;
  price_cents: number | null;
  status: GiftStatus;
  stash_item_id: string | null;
  purchased_by_user_id: string | null;
};

export type TrackerRecipient = {
  id: string;
  name: string;
  lead_user_id: string | null;
  budget_cents: number | null;
  notes: string;
  items: TrackerGift[];
};

export type Tracker = {
  id: string;
  invite_token: string;
  members: TrackerMember[];
  recipients: TrackerRecipient[];
};

export const giftStatusLabels: Record<GiftStatus, string> = { idea: 'Idea', bought: 'Bought', wrapped: 'Wrapped' };

export function needsGift(recipient: TrackerRecipient) {
  return recipient.items.every((item) => item.status === 'idea');
}

export function cents(value: FormDataEntryValue | null) {
  return value === null || value === '' ? null : Math.round(Number(value) * 100);
}
