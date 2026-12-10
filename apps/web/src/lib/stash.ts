export type Item = {
  id: string;
  title: string;
  url: string;
  image_url: string;
  price_cents: number | null;
  notes: string;
  tags: string[];
  is_favorite: boolean;
  is_private?: boolean;
  sort_order: number;
  is_purchased: boolean;
  is_purchased_by_me?: boolean;
  buyer_name?: string;
  store_name?: string;
  order_number?: string;
  purchased_at?: string;
};

export type Wishlist = {
  id: string;
  title: string;
  description: string;
  share_slug: string;
  show_purchased_status: boolean;
  reveal_buyer_details: boolean;
};

export type FullWishlist = Wishlist & { items: Item[] };
export type SharedWishlist = Pick<Wishlist, 'title' | 'description'> & { items: Item[] };
export type Metadata = Pick<Item, 'title' | 'image_url' | 'price_cents'> & { suggested_title?: string; warning?: string };

export class APIError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message);
  }
}

export async function api<T>(path: string, method = 'GET', body?: object): Promise<T> {
  const response = await fetch(path, {
    method,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body)
  });
  if (!response.ok) {
    const error = await response.json().catch(() => ({}));
    throw new APIError(response.status, error.code ?? '', error.message ?? 'Something went wrong. Please try again.');
  }
  return response.status === 204 ? undefined as T : await response.json() as T;
}

export function message(error: unknown) {
  return error instanceof APIError ? error.message : 'Couldn’t reach Stash. Please try again.';
}

export function isProductLink(raw: string) {
  try {
    const url = new URL(raw);
    return ['http:', 'https:'].includes(url.protocol) && !!url.hostname;
  } catch {
    return false;
  }
}

const dollars = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' });
export function price(cents: number) {
  return dollars.format(cents / 100);
}
