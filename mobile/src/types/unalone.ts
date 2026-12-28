export type MeetupMode = 'open' | 'approval';
export type MeetupStatus = 'active' | 'closed';
export type MembershipStatus = 'none' | 'creator' | 'joined' | 'pending' | 'rejected';
export type JoinRequestStatus = 'pending' | 'accepted' | 'rejected' | 'cancelled' | 'expired';
export type MessageType = 'text' | 'sticker' | 'system';
export type MessageSendStatus = 'sent' | 'sending' | 'failed';

export type StickerId = 'wave' | 'on_my_way' | 'here' | 'chai' | 'shy' | 'thanks';

export interface Sticker {
  id: StickerId;
  name: string;
  label: string;
  accessibilityLabel: string;
  description: string;
}

export interface PublicUser {
  id: string;
  display_name: string;
  bio: string;
  languages: string[];
  initials: string;
}

export interface User extends PublicUser {
  email: string;
  date_of_birth: string; // YYYY-MM-DD (18+ enforced on client & server)
  created_at: string;
  has_completed_first_meetup: boolean;
}

export interface ExactVenue {
  name: string;
  address: string;
  note?: string;
}

export interface Meetup {
  id: string;
  creator_id: string;
  creator: PublicUser;
  title: string;
  description: string;
  activity_category: string;
  mode: MeetupMode;
  status: MeetupStatus;
  max_capacity: number; // includes creator
  participant_count: number;
  languages: string[];
  /** Approximate public area shown in discovery (never exact coordinates). */
  approximate_area: string;
  approx_lat: number;
  approx_lng: number;
  /** Exact venue only returned/shown to authorized participants. */
  exact_venue?: ExactVenue;
  /** Map hotspot display position for placeholder map canvas (0-1 normalized). */
  map_x: number;
  map_y: number;
  /** Proposed optional field from docs/ui-ux-spec.md §8 (pending backend confirmation). */
  start_time?: string;
  created_at: string;
  updated_at: string;
  closed_at?: string;
  needs_reconfirmation?: boolean;
  /** Client-resolved state for the current signed-in user. */
  membership_status: MembershipStatus;
  pending_request_id?: string;
  participants: PublicUser[];
}

export interface JoinRequest {
  id: string;
  meetup_id: string;
  user_id: string;
  requester: PublicUser;
  message?: string;
  status: JoinRequestStatus;
  created_at: string;
}

export interface Message {
  id: string;
  meetup_id: string;
  sender_id: string;
  sender_name: string;
  type: MessageType;
  text?: string;
  /** Proposed sticker payload format (pending backend confirmation). */
  sticker_id?: StickerId;
  created_at: string;
  send_status: MessageSendStatus;
}

export interface BlockedUser {
  id: string;
  user: PublicUser;
  blocked_at: string;
}

export type ReportReason =
  | 'harassment'
  | 'unsafe_behavior'
  | 'spam'
  | 'inappropriate_venue'
  | 'other';

export interface ReportPayload {
  target_type: 'user' | 'meetup' | 'message';
  target_id: string;
  reported_user_id?: string;
  meetup_id?: string;
  reason: ReportReason;
  details?: string;
}

export interface CreateMeetupInput {
  title: string;
  description: string;
  activity_category: string;
  approximate_area: string;
  exact_venue: ExactVenue;
  mode: MeetupMode;
  max_capacity: number;
  languages: string[];
  start_time?: string;
}

export interface UpdateProfileInput {
  display_name: string;
  bio: string;
  languages: string[];
}

export interface RegisterInput {
  email: string;
  password: string;
  display_name: string;
  date_of_birth: string; // YYYY-MM-DD
  bio?: string;
  languages?: string[];
}

export interface LoginInput {
  email: string;
  password: string;
}

export interface AuthSession {
  access_token: string;
  refresh_token: string;
  user: User;
}

export interface NearbyQuery {
  area?: string;
  lat?: number;
  lng?: number;
  radius_km?: number;
}

export interface SendMessageInput {
  type: 'text' | 'sticker';
  text?: string;
  sticker_id?: StickerId;
}

/** Real-time WebSocket event names matching docs/mvp-plan.md §8. */
export type RealtimeEventType =
  | 'meetup.created'
  | 'meetup.updated'
  | 'meetup.closed'
  | 'join_request.created'
  | 'join_request.accepted'
  | 'join_request.rejected'
  | 'meetup.participant_joined'
  | 'meetup.participant_left'
  | 'chat.message_created';

export interface ApiError {
  status: number;
  message: string;
  code?: string;
}
