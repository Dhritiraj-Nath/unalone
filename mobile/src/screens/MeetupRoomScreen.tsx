import React, { useEffect, useRef, useState } from 'react';
import {
  Animated,
  KeyboardAvoidingView,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { NativeStackScreenProps } from '@react-navigation/native-stack';
import { Ionicons } from '@expo/vector-icons';
import { ConfirmModal } from '../components/ConfirmModal';
import { OfflineBanner } from '../components/OfflineBanner';
import { PillButton } from '../components/PillButton';
import { SafetyActionSheet } from '../components/SafetyActionSheet';
import { StatusBadge } from '../components/StatusBadge';
import { StickerArtwork } from '../components/StickerArtwork';
import { StickerPicker } from '../components/StickerPicker';
import { WarmCard } from '../components/WarmCard';
import { useApp } from '../context/AppContext';
import { STICKER_BY_ID, SUGGESTED_OPENERS } from '../data/mockData';
import { useReducedMotion } from '../hooks/useReducedMotion';
import { useTheme } from '../hooks/useTheme';
import { RootStackParamList } from '../navigation/types';
import { PublicUser, StickerId } from '../types/unalone';

type Props = NativeStackScreenProps<RootStackParamList, 'MeetupRoom'>;

function formatTime(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return '';
  const hours = date.getHours();
  const minutes = String(date.getMinutes()).padStart(2, '0');
  const suffix = hours >= 12 ? 'PM' : 'AM';
  const h12 = hours % 12 === 0 ? 12 : hours % 12;
  return `${h12}:${minutes} ${suffix}`;
}

export function MeetupRoomScreen({ route, navigation }: Props) {
  const { meetupId } = route.params;
  const {
    meetups,
    user,
    messages,
    joinRequests,
    preview,
    safetyTipDismissed,
    firstJoinBannerMeetupId,
    acceptedBannerMeetupId,
    dismissSafetyTip,
    clearFirstJoinBanner,
    clearAcceptedBanner,
    sendTextMessage,
    sendStickerMessage,
    retryMessage,
    closeMeetup,
    leaveMeetup,
    isUserBlocked,
    setPreviewFlag,
  } = useApp();
  const theme = useTheme(preview.themeOverride);
  const reducedMotion = useReducedMotion();

  const meetup = meetups.find((m) => m.id === meetupId);
  const [draft, setDraft] = useState('');
  const [showStickers, setShowStickers] = useState(false);
  const [showParticipants, setShowParticipants] = useState(false);
  const [confirmCloseOpen, setConfirmCloseOpen] = useState(false);
  const [confirmLeaveOpen, setConfirmLeaveOpen] = useState(false);
  const [showJustClosedThanks, setShowJustClosedThanks] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const [safetyTarget, setSafetyTarget] = useState<{
    user: PublicUser;
    targetType: 'user' | 'message';
    targetId: string;
  } | null>(null);

  const scrollRef = useRef<React.ComponentRef<typeof ScrollView>>(null);
  const scrollTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const celebrationOpacity = useRef(new Animated.Value(reducedMotion ? 1 : 0)).current;

  useEffect(() => {
    return () => {
      if (scrollTimerRef.current) {
        clearTimeout(scrollTimerRef.current);
      }
    };
  }, []);

  const scheduleScrollToEnd = () => {
    if (scrollTimerRef.current) {
      clearTimeout(scrollTimerRef.current);
    }
    scrollTimerRef.current = setTimeout(() => {
      scrollRef.current?.scrollToEnd({ animated: !reducedMotion });
    }, 80);
  };

  const showFirstJoinBanner = firstJoinBannerMeetupId === meetupId;
  const showAcceptedBanner = acceptedBannerMeetupId === meetupId;

  useEffect(() => {
    if (showFirstJoinBanner || showAcceptedBanner) {
      if (reducedMotion) {
        celebrationOpacity.setValue(1);
      } else {
        celebrationOpacity.setValue(0);
        Animated.timing(celebrationOpacity, {
          toValue: 1,
          duration: 320,
          useNativeDriver: true,
        }).start();
      }
    }
  }, [showFirstJoinBanner, showAcceptedBanner, reducedMotion, celebrationOpacity]);

  if (!meetup) {
    return (
      <SafeAreaView style={[styles.safe, { backgroundColor: theme.colors.background }]}>
        <View style={[styles.center, { padding: theme.spacing.md }]}>
          <Text style={[theme.typography.sectionTitle, { color: theme.colors.text }]}>
            Meetup room unavailable
          </Text>
          <PillButton
            label="Go back"
            onPress={() => navigation.goBack()}
            style={{ marginTop: theme.spacing.sm }}
          />
        </View>
      </SafeAreaView>
    );
  }

  const isCreator = meetup.membership_status === 'creator';
  const isMember = isCreator || meetup.membership_status === 'joined';
  const isClosed = meetup.status === 'closed';

  // Pending & rejected users never access participant chat (docs/mvp-plan.md §11).
  if (!isMember) {
    return (
      <SafeAreaView style={[styles.safe, { backgroundColor: theme.colors.background }]}>
        <View style={[styles.center, { padding: theme.spacing.md }]}>
          <Ionicons name="lock-closed-outline" size={32} color={theme.colors.textSecondary} />
          <Text
            style={[
              theme.typography.sectionTitle,
              { color: theme.colors.text, marginTop: theme.spacing.xs, textAlign: 'center' },
            ]}
          >
            Join to open this room
          </Text>
          <Text
            style={[
              theme.typography.body,
              { color: theme.colors.textSecondary, marginTop: theme.spacing.tight, textAlign: 'center' },
            ]}
          >
            Exact venue details and chat are available only to members.
          </Text>
          <PillButton
            label="Back to details"
            onPress={() => navigation.replace('MeetupDetails', { meetupId: meetup.id })}
            style={{ marginTop: theme.spacing.sm }}
          />
        </View>
      </SafeAreaView>
    );
  }

  const roomMessages = (messages[meetup.id] ?? []).filter(
    (msg) => !isUserBlocked(msg.sender_id)
  );
  const visibleParticipants = meetup.participants.filter(
    (p) => !isUserBlocked(p.id)
  );
  const pendingRequests = (joinRequests[meetup.id] ?? []).filter(
    (r) => r.status === 'pending' && !isUserBlocked(r.user_id)
  );

  const handleSendText = (overrideText?: string) => {
    const trimmed = (overrideText ?? draft).trim();
    if (!trimmed || isClosed) return;
    sendTextMessage(meetup.id, trimmed);
    if (overrideText === undefined) {
      setDraft('');
    }
    scheduleScrollToEnd();
  };

  const handleSendSticker = (stickerId: StickerId) => {
    if (isClosed) return;
    sendStickerMessage(meetup.id, stickerId);
    setShowStickers(false);
    scheduleScrollToEnd();
  };

  const handleCloseConfirm = () => {
    setConfirmCloseOpen(false);
    closeMeetup(meetup.id);
    setShowJustClosedThanks(true);
  };

  const handleLeaveConfirm = () => {
    setConfirmLeaveOpen(false);
    const { closedMeetup } = leaveMeetup(meetup.id);
    if (closedMeetup) {
      setShowJustClosedThanks(true);
    } else {
      navigation.navigate('MainTabs', { screen: 'MyMeetups' });
    }
  };

  const findParticipant = (userId: string, fallbackName: string): PublicUser => {
    const existing = meetup.participants.find((p) => p.id === userId);
    if (existing) return existing;
    return {
      id: userId,
      display_name: fallbackName,
      initials: fallbackName.slice(0, 2).toUpperCase(),
      bio: '',
      languages: [],
    };
  };

  return (
    <SafeAreaView
      style={[styles.safe, { backgroundColor: theme.colors.background }]}
      edges={['bottom']}
    >
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        style={styles.flex}
        keyboardVerticalOffset={Platform.OS === 'ios' ? 90 : 0}
      >
        <ScrollView
          ref={scrollRef}
          contentContainerStyle={[styles.scroll, { padding: theme.spacing.sm }]}
          keyboardShouldPersistTaps="handled"
        >
          {/* Offline Banner */}
          {preview.isOffline ? (
            <OfflineBanner
              message="You’re offline. Unsent messages show a Retry button."
              onRetry={() => setPreviewFlag('isOffline', false)}
            />
          ) : null}

          {/* Notice toast */}
          {notice ? (
            <WarmCard muted style={{ marginBottom: theme.spacing.xs }}>
              <View style={styles.rowBetween}>
                <Text style={[theme.typography.caption, styles.flex, { color: theme.colors.text }]}>
                  {notice}
                </Text>
                <Pressable
                  onPress={() => setNotice(null)}
                  accessibilityRole="button"
                  accessibilityLabel="Dismiss message"
                  style={styles.smallHit}
                >
                  <Ionicons name="close" size={18} color={theme.colors.textSecondary} />
                </Pressable>
              </View>
            </WarmCard>
          ) : null}

          {/* Feel-good moment: First join */}
          {showFirstJoinBanner ? (
            <Animated.View style={{ opacity: celebrationOpacity, marginBottom: theme.spacing.xs }}>
              <WarmCard
                style={{
                  backgroundColor: theme.colors.accentSoft,
                  borderColor: theme.colors.accent,
                }}
              >
                <View style={styles.rowCenter}>
                  <StickerArtwork stickerId="wave" size={44} />
                  <View style={[styles.flex, { marginLeft: 12 }]}>
                    <Text style={[theme.typography.label, { color: theme.colors.text }]}>
                      You’re in! Saying hi is a great start.
                    </Text>
                    <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
                      Tap a sticker below whenever you’re ready.
                    </Text>
                  </View>
                  <Pressable
                    onPress={clearFirstJoinBanner}
                    accessibilityRole="button"
                    accessibilityLabel="Dismiss welcome message"
                    style={styles.smallHit}
                  >
                    <Ionicons name="close" size={18} color={theme.colors.textSecondary} />
                  </Pressable>
                </View>
              </WarmCard>
            </Animated.View>
          ) : null}

          {/* Feel-good moment: Request accepted */}
          {showAcceptedBanner ? (
            <Animated.View style={{ opacity: celebrationOpacity, marginBottom: theme.spacing.xs }}>
              <WarmCard
                style={{
                  backgroundColor: theme.colors.successBg,
                }}
              >
                <View style={styles.rowCenter}>
                  <Ionicons name="checkmark-circle-outline" size={24} color={theme.colors.successText} />
                  <Text style={[theme.typography.label, styles.flex, { color: theme.colors.successText, marginLeft: 8 }]}>
                    Good news, there’s a spot for you.
                  </Text>
                  <Pressable
                    onPress={clearAcceptedBanner}
                    accessibilityRole="button"
                    accessibilityLabel="Dismiss notice"
                    style={styles.smallHit}
                  >
                    <Ionicons name="close" size={18} color={theme.colors.successText} />
                  </Pressable>
                </View>
              </WarmCard>
            </Animated.View>
          ) : null}

          {/* Pinned Exact Venue card (stays visible even after closing) */}
          <WarmCard style={{ marginBottom: theme.spacing.xs }}>
            <View style={styles.rowBetween}>
              <View style={styles.badges}>
                {isClosed ? <StatusBadge kind="closed" /> : <StatusBadge kind={isCreator ? 'hosting' : 'joined'} />}
                <StatusBadge kind={meetup.mode} />
              </View>
              <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
                {meetup.participant_count}/{meetup.max_capacity} people
              </Text>
            </View>

            <Text
              style={[
                theme.typography.sectionTitle,
                { color: theme.colors.text, marginTop: theme.spacing.xs },
              ]}
            >
              {meetup.title}
            </Text>

            <View
              style={[
                styles.venuePin,
                {
                  backgroundColor: theme.colors.surfaceMuted,
                  borderRadius: theme.radii.input,
                  marginTop: theme.spacing.xs,
                },
              ]}
            >
              <Ionicons
                name="pin-outline"
                size={18}
                color={theme.colors.accent}
                style={{ marginRight: 8, marginTop: 2 }}
              />
              <View style={styles.flex}>
                <Text style={[theme.typography.label, { color: theme.colors.text }]}>
                  {meetup.exact_venue?.name ?? meetup.approximate_area}
                </Text>
                {meetup.exact_venue?.address ? (
                  <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
                    {meetup.exact_venue.address}
                  </Text>
                ) : null}
                {meetup.exact_venue?.note ? (
                  <Text style={[theme.typography.caption, { color: theme.colors.textSecondary, marginTop: 2 }]}>
                    {meetup.exact_venue.note}
                  </Text>
                ) : null}
                {meetup.start_time ? (
                  <Text style={[theme.typography.caption, { color: theme.colors.accent, marginTop: 2 }]}>
                    {meetup.start_time}
                  </Text>
                ) : null}
              </View>
            </View>

            {/* Quick actions row inside room */}
            <View style={styles.roomActions}>
              <Pressable
                onPress={() => setShowParticipants((v) => !v)}
                accessibilityRole="button"
                accessibilityState={{ expanded: showParticipants }}
                style={[
                  styles.inlineAction,
                  {
                    minHeight: theme.minTouchTarget,
                    borderRadius: theme.radii.pill,
                    backgroundColor: theme.colors.background,
                    borderColor: theme.colors.border,
                  },
                ]}
              >
                <Ionicons name="people-outline" size={16} color={theme.colors.text} style={{ marginRight: 6 }} />
                <Text style={[theme.typography.caption, { color: theme.colors.text }]}>
                  People ({visibleParticipants.length})
                </Text>
              </Pressable>

              {isCreator && meetup.mode === 'approval' && !isClosed ? (
                <Pressable
                  onPress={() => navigation.navigate('JoinRequests', { meetupId: meetup.id })}
                  accessibilityRole="button"
                  accessibilityLabel={`Open join requests, ${pendingRequests.length} waiting`}
                  style={[
                    styles.inlineAction,
                    {
                      minHeight: theme.minTouchTarget,
                      borderRadius: theme.radii.pill,
                      backgroundColor:
                        pendingRequests.length > 0
                          ? theme.colors.warningBg
                          : theme.colors.background,
                      borderColor: theme.colors.border,
                    },
                  ]}
                >
                  <Ionicons
                    name="mail-unread-outline"
                    size={16}
                    color={
                      pendingRequests.length > 0
                        ? theme.colors.warningText
                        : theme.colors.text
                    }
                    style={{ marginRight: 6 }}
                  />
                  <Text
                    style={[
                      theme.typography.caption,
                      {
                        color:
                          pendingRequests.length > 0
                            ? theme.colors.warningText
                            : theme.colors.text,
                      },
                    ]}
                  >
                    Requests ({pendingRequests.length})
                  </Text>
                </Pressable>
              ) : null}

              {!isClosed ? (
                isCreator ? (
                  <>
                    <Pressable
                      onPress={() => setConfirmCloseOpen(true)}
                      accessibilityRole="button"
                      accessibilityLabel="Close meetup"
                      style={[
                        styles.inlineAction,
                        {
                          minHeight: theme.minTouchTarget,
                          borderRadius: theme.radii.pill,
                          backgroundColor: theme.colors.background,
                          borderColor: theme.colors.border,
                        },
                      ]}
                    >
                      <Ionicons name="lock-closed-outline" size={16} color={theme.colors.text} style={{ marginRight: 6 }} />
                      <Text style={[theme.typography.caption, { color: theme.colors.text }]}>
                        Close meetup
                      </Text>
                    </Pressable>
                    <Pressable
                      onPress={() => setConfirmLeaveOpen(true)}
                      accessibilityRole="button"
                      accessibilityLabel="Leave meetup (closes meetup)"
                      style={[
                        styles.inlineAction,
                        {
                          minHeight: theme.minTouchTarget,
                          borderRadius: theme.radii.pill,
                          backgroundColor: theme.colors.dangerBg,
                          borderColor: 'transparent',
                        },
                      ]}
                    >
                      <Text style={[theme.typography.caption, { color: theme.colors.dangerText }]}>
                        Leave
                      </Text>
                    </Pressable>
                  </>
                ) : (
                  <Pressable
                    onPress={() => setConfirmLeaveOpen(true)}
                    accessibilityRole="button"
                    accessibilityLabel="Leave meetup"
                    style={[
                      styles.inlineAction,
                      {
                        minHeight: theme.minTouchTarget,
                        borderRadius: theme.radii.pill,
                        backgroundColor: theme.colors.background,
                        borderColor: theme.colors.border,
                      },
                    ]}
                  >
                    <Ionicons name="exit-outline" size={16} color={theme.colors.textSecondary} style={{ marginRight: 6 }} />
                    <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
                      Leave
                    </Text>
                  </Pressable>
                )
              ) : null}
            </View>

            {/* Expandable participants list with Report / Block */}
            {showParticipants ? (
              <View
                style={[
                  styles.participantsList,
                  { borderTopColor: theme.colors.border, marginTop: theme.spacing.xs },
                ]}
              >
                {visibleParticipants.map((person) => {
                  const isMe = person.id === user?.id;
                  const isHost = person.id === meetup.creator_id;
                  return (
                    <View
                      key={person.id}
                      style={[
                        styles.participantRow,
                        { minHeight: theme.minTouchTarget },
                      ]}
                    >
                      <View
                        style={[
                          styles.avatarSmall,
                          { backgroundColor: theme.colors.accentSoft },
                        ]}
                      >
                        <Text style={[theme.typography.caption, { color: theme.colors.accent }]}>
                          {person.initials}
                        </Text>
                      </View>
                      <View style={styles.flex}>
                        <Text style={[theme.typography.body, { color: theme.colors.text }]}>
                          {person.display_name}
                          {isMe ? ' (You)' : ''}
                          {isHost ? ' · Host' : ''}
                        </Text>
                      </View>
                      {!isMe ? (
                        <Pressable
                          onPress={() =>
                            setSafetyTarget({
                              user: person,
                              targetType: 'user',
                              targetId: person.id,
                            })
                          }
                          accessibilityRole="button"
                          accessibilityLabel={`Report or block ${person.display_name}`}
                          style={styles.smallHit}
                        >
                          <Ionicons
                            name="ellipsis-horizontal"
                            size={20}
                            color={theme.colors.textSecondary}
                          />
                        </Pressable>
                      ) : null}
                    </View>
                  );
                })}
              </View>
            ) : null}
          </WarmCard>

          {/* First-meetup safety tip */}
          {!safetyTipDismissed && !isClosed ? (
            <WarmCard muted style={{ marginBottom: theme.spacing.xs }}>
              <View style={styles.rowCenter}>
                <Ionicons
                  name="shield-checkmark-outline"
                  size={20}
                  color={theme.colors.accent}
                  style={{ marginRight: 10 }}
                />
                <View style={styles.flex}>
                  <Text style={[theme.typography.label, { color: theme.colors.text }]}>
                    First-meetup safety tip
                  </Text>
                  <Text style={[theme.typography.caption, { color: theme.colors.textSecondary, marginTop: 2 }]}>
                    Stick to the public venue, let a friend know where you’re going, and feel free to leave anytime. Report or Block is on every profile and message.
                  </Text>
                </View>
                <Pressable
                  onPress={dismissSafetyTip}
                  accessibilityRole="button"
                  accessibilityLabel="Got it, dismiss safety tip"
                  style={styles.smallHit}
                >
                  <Ionicons name="close" size={18} color={theme.colors.textSecondary} />
                </Pressable>
              </View>
            </WarmCard>
          ) : null}

          {/* After closing warm moment */}
          {isClosed || showJustClosedThanks ? (
            <WarmCard
              muted
              style={{ marginBottom: theme.spacing.sm, alignItems: 'center' }}
            >
              <View
                accessible
                accessibilityLabel="Thanks sticker: That was fun"
              >
                <StickerArtwork stickerId="thanks" size={56} showLabel label="That was fun" />
              </View>
              <Text
                style={[
                  theme.typography.label,
                  { color: theme.colors.text, marginTop: theme.spacing.xs, textAlign: 'center' },
                ]}
              >
                Hope you had a good time
              </Text>
              <Text
                style={[
                  theme.typography.caption,
                  { color: theme.colors.textSecondary, textAlign: 'center', marginTop: 2 },
                ]}
              >
                This meetup is closed. Chat history and venue details stay visible for members.
              </Text>
            </WarmCard>
          ) : null}

          {/* Empty chat: Wave and Shy one-tap sticker openers */}
          {roomMessages.length === 0 ? (
            <WarmCard style={styles.emptyChat}>
              <Text
                style={[
                  theme.typography.sectionTitle,
                  { color: theme.colors.text, textAlign: 'center' },
                ]}
              >
                Break the ice gently
              </Text>
              <Text
                style={[
                  theme.typography.caption,
                  { color: theme.colors.textSecondary, textAlign: 'center', marginTop: 4 },
                ]}
              >
                No pressure—send a one-tap sticker to say hi.
              </Text>

              {!isClosed ? (
                <>
                  <View style={styles.openersRow}>
                    <Pressable
                      onPress={() => handleSendSticker('wave')}
                      accessibilityRole="button"
                      accessibilityLabel="Wave sticker: Hi all!"
                      style={[
                        styles.openerTile,
                        {
                          minHeight: theme.minTouchTarget,
                          backgroundColor: theme.colors.surfaceMuted,
                          borderRadius: theme.radii.card,
                          borderColor: theme.colors.border,
                        },
                      ]}
                    >
                      <StickerArtwork stickerId="wave" size={52} showLabel label="Hi all!" />
                    </Pressable>
                    <Pressable
                      onPress={() => handleSendSticker('shy')}
                      accessibilityRole="button"
                      accessibilityLabel="Shy sticker: First time here"
                      style={[
                        styles.openerTile,
                        {
                          minHeight: theme.minTouchTarget,
                          backgroundColor: theme.colors.surfaceMuted,
                          borderRadius: theme.radii.card,
                          borderColor: theme.colors.border,
                        },
                      ]}
                    >
                      <StickerArtwork stickerId="shy" size={52} showLabel label="First time here" />
                    </Pressable>
                  </View>

                  <Text
                    style={[
                      theme.typography.caption,
                      { color: theme.colors.textSecondary, marginTop: theme.spacing.sm, marginBottom: 6 },
                    ]}
                  >
                    Or tap a suggested hello:
                  </Text>
                  <View style={styles.suggestedList}>
                    {SUGGESTED_OPENERS.map((line) => (
                      <Pressable
                        key={line}
                        onPress={() => handleSendText(line)}
                        accessibilityRole="button"
                        accessibilityLabel={`Send message: ${line}`}
                        style={[
                          styles.suggestedChip,
                          {
                            minHeight: theme.minTouchTarget,
                            backgroundColor: theme.colors.background,
                            borderColor: theme.colors.border,
                            borderRadius: theme.radii.pill,
                          },
                        ]}
                      >
                        <Text style={[theme.typography.caption, { color: theme.colors.text }]}>
                          {line}
                        </Text>
                      </Pressable>
                    ))}
                  </View>
                </>
              ) : null}
            </WarmCard>
          ) : (
            /* Message thread */
            <View style={styles.messagesWrap}>
              {roomMessages.map((msg) => {
                const isMine = msg.sender_id === user?.id;
                const isFailed = msg.send_status === 'failed';
                const sticker = msg.sticker_id ? STICKER_BY_ID[msg.sticker_id] : undefined;

                return (
                  <View
                    key={msg.id}
                    style={[
                      styles.msgRow,
                      isMine ? styles.msgMine : styles.msgOther,
                    ]}
                  >
                    {!isMine ? (
                      <Text
                        style={[
                          theme.typography.caption,
                          { color: theme.colors.textSecondary, marginBottom: 2, marginLeft: 4 },
                        ]}
                      >
                        {msg.sender_name}
                      </Text>
                    ) : null}

                    <View style={styles.bubbleLine}>
                      <View
                        accessible
                        accessibilityLabel={
                          msg.type === 'sticker' && sticker
                            ? `${isMine ? 'You' : msg.sender_name} sent ${sticker.accessibilityLabel}`
                            : `${isMine ? 'You' : msg.sender_name}: ${msg.text ?? ''}`
                        }
                        style={[
                          styles.bubble,
                          {
                            backgroundColor:
                              msg.type === 'sticker'
                                ? 'transparent'
                                : isMine
                                  ? theme.colors.accent
                                  : theme.colors.card,
                            borderColor:
                              msg.type === 'sticker'
                                ? 'transparent'
                                : isMine
                                  ? theme.colors.accent
                                  : theme.colors.border,
                            borderRadius: theme.radii.card,
                          },
                        ]}
                      >
                        {msg.type === 'sticker' && msg.sticker_id ? (
                          <StickerArtwork
                            stickerId={msg.sticker_id}
                            size={68}
                            showLabel
                            label={sticker?.label}
                          />
                        ) : (
                          <Text
                            style={[
                              theme.typography.body,
                              {
                                color: isMine
                                  ? theme.colors.textOnAccent
                                  : theme.colors.text,
                              },
                            ]}
                          >
                            {msg.text}
                          </Text>
                        )}
                      </View>

                      {!isMine ? (
                        <Pressable
                          onPress={() =>
                            setSafetyTarget({
                              user: findParticipant(msg.sender_id, msg.sender_name),
                              targetType: 'message',
                              targetId: msg.id,
                            })
                          }
                          accessibilityRole="button"
                          accessibilityLabel={`Report or block ${msg.sender_name}`}
                          style={styles.msgSafetyHit}
                        >
                          <Ionicons
                            name="flag-outline"
                            size={15}
                            color={theme.colors.textSecondary}
                          />
                        </Pressable>
                      ) : null}
                    </View>

                    <View style={[styles.metaRow, isMine && { justifyContent: 'flex-end' }]}>
                      <Text
                        style={[
                          theme.typography.caption,
                          { color: theme.colors.textSecondary, fontSize: 12 },
                        ]}
                      >
                        {formatTime(msg.created_at)}
                      </Text>

                      {isFailed ? (
                        <Pressable
                          onPress={() => {
                            if (preview.isOffline) {
                              setNotice('Still offline. Reconnect first, then tap Retry.');
                            } else {
                              retryMessage(meetup.id, msg.id);
                            }
                          }}
                          accessibilityRole="button"
                          accessibilityLabel="Message not sent. Tap to retry."
                          style={[
                            styles.retryPill,
                            {
                              minHeight: theme.minTouchTarget,
                              minWidth: theme.minTouchTarget,
                              backgroundColor: theme.colors.warningBg,
                              borderRadius: theme.radii.pill,
                            },
                          ]}
                        >
                          <Ionicons
                            name="refresh"
                            size={14}
                            color={theme.colors.warningText}
                            style={{ marginRight: 4 }}
                          />
                          <Text style={[theme.typography.caption, { color: theme.colors.warningText }]}>
                            Not sent · Retry
                          </Text>
                        </Pressable>
                      ) : null}
                    </View>
                  </View>
                );
              })}
            </View>
          )}
        </ScrollView>

        {/* Sticker Picker */}
        {!isClosed && showStickers ? (
          <View style={{ paddingHorizontal: theme.spacing.sm, paddingBottom: theme.spacing.xs }}>
            <StickerPicker onSelect={handleSendSticker} />
          </View>
        ) : null}

        {/* Composer or Read-Only Closed Footer */}
        {isClosed ? (
          <View
            style={[
              styles.closedFooter,
              {
                backgroundColor: theme.colors.surfaceMuted,
                borderTopColor: theme.colors.border,
              },
            ]}
          >
            <Ionicons
              name="lock-closed-outline"
              size={18}
              color={theme.colors.textSecondary}
              style={{ marginRight: 8 }}
            />
            <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
              Closed · Chat is read-only for members
            </Text>
          </View>
        ) : (
          <View
            style={[
              styles.composer,
              {
                backgroundColor: theme.colors.card,
                borderTopColor: theme.colors.border,
              },
            ]}
          >
            <Pressable
              onPress={() => setShowStickers((v) => !v)}
              accessibilityRole="button"
              accessibilityLabel={showStickers ? 'Hide stickers' : 'Open stickers'}
              accessibilityState={{ expanded: showStickers }}
              style={[
                styles.stickerToggle,
                {
                  backgroundColor: showStickers
                    ? theme.colors.accentSoft
                    : theme.colors.surfaceMuted,
                  borderRadius: theme.radii.pill,
                },
              ]}
            >
              <Ionicons
                name={showStickers ? 'close' : 'happy-outline'}
                size={22}
                color={showStickers ? theme.colors.accent : theme.colors.text}
              />
            </Pressable>

            <TextInput
              value={draft}
              onChangeText={setDraft}
              placeholder="Write a warm message…"
              placeholderTextColor={theme.colors.textSecondary}
              multiline
              style={[
                theme.typography.body,
                styles.composerInput,
                {
                  color: theme.colors.text,
                  backgroundColor: theme.colors.background,
                  borderColor: theme.colors.border,
                  borderRadius: theme.radii.card,
                  minHeight: theme.minTouchTarget,
                },
              ]}
              accessibilityLabel="Message input"
            />

            <Pressable
              onPress={() => handleSendText()}
              disabled={!draft.trim()}
              accessibilityRole="button"
              accessibilityLabel="Send message"
              accessibilityState={{ disabled: !draft.trim() }}
              style={[
                styles.sendButton,
                {
                  backgroundColor: draft.trim()
                    ? theme.colors.accent
                    : theme.colors.neutralBg,
                  borderRadius: theme.radii.pill,
                },
              ]}
            >
              <Ionicons
                name="send"
                size={18}
                color={
                  draft.trim()
                    ? theme.colors.textOnAccent
                    : theme.colors.neutralText
                }
              />
            </Pressable>
          </View>
        )}
      </KeyboardAvoidingView>

      <ConfirmModal
        visible={confirmCloseOpen}
        title="Close this meetup?"
        body="New joins and messages will stop, and any pending requests will expire. Chat history and the exact venue stay visible to members."
        confirmLabel="Close meetup"
        cancelLabel="Keep open"
        onConfirm={handleCloseConfirm}
        onCancel={() => setConfirmCloseOpen(false)}
      />

      <ConfirmModal
        visible={confirmLeaveOpen}
        title={isCreator ? 'Leaving closes this meetup' : 'Leave this meetup?'}
        body={
          isCreator
            ? 'As the host, leaving closes the meetup for everyone. Chat history and exact venue stay visible as read-only for members.'
            : 'Your spot will open up for someone else, and you won’t receive new messages from this room.'
        }
        confirmLabel={isCreator ? 'Close & leave' : 'Leave meetup'}
        cancelLabel="Stay"
        destructive={isCreator}
        onConfirm={handleLeaveConfirm}
        onCancel={() => setConfirmLeaveOpen(false)}
      />

      <SafetyActionSheet
        visible={safetyTarget !== null}
        targetUser={safetyTarget?.user ?? null}
        meetupId={meetup.id}
        targetType={safetyTarget?.targetType ?? 'user'}
        targetId={safetyTarget?.targetId}
        onClose={() => setSafetyTarget(null)}
        onActionDone={(msg) => setNotice(msg)}
      />
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  flex: { flex: 1 },
  center: { flex: 1, justifyContent: 'center', alignItems: 'center' },
  scroll: { paddingBottom: 20 },
  rowBetween: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 8,
  },
  rowCenter: {
    flexDirection: 'row',
    alignItems: 'flex-start',
  },
  badges: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 6,
  },
  venuePin: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    padding: 12,
  },
  roomActions: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
    marginTop: 12,
  },
  inlineAction: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 14,
    borderWidth: StyleSheet.hairlineWidth,
  },
  participantsList: {
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingTop: 8,
  },
  participantRow: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  avatarSmall: {
    width: 32,
    height: 32,
    borderRadius: 16,
    alignItems: 'center',
    justifyContent: 'center',
    marginRight: 10,
  },
  smallHit: {
    minWidth: 48,
    minHeight: 48,
    alignItems: 'center',
    justifyContent: 'center',
    marginRight: -10,
    marginTop: -10,
  },
  emptyChat: {
    alignItems: 'center',
    paddingVertical: 20,
    marginTop: 4,
  },
  openersRow: {
    flexDirection: 'row',
    gap: 12,
    marginTop: 16,
  },
  openerTile: {
    minWidth: 112,
    paddingVertical: 12,
    paddingHorizontal: 14,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
  },
  suggestedList: {
    gap: 8,
    alignSelf: 'stretch',
  },
  suggestedChip: {
    borderWidth: 1,
    paddingHorizontal: 14,
    paddingVertical: 10,
    justifyContent: 'center',
    alignItems: 'center',
  },
  messagesWrap: {
    gap: 12,
    marginTop: 6,
  },
  msgRow: {
    maxWidth: '88%',
  },
  msgMine: {
    alignSelf: 'flex-end',
  },
  msgOther: {
    alignSelf: 'flex-start',
  },
  bubbleLine: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
  },
  bubble: {
    paddingHorizontal: 14,
    paddingVertical: 10,
    borderWidth: StyleSheet.hairlineWidth,
  },
  msgSafetyHit: {
    minWidth: 48,
    minHeight: 48,
    alignItems: 'center',
    justifyContent: 'center',
  },
  metaRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    marginTop: 4,
    marginHorizontal: 4,
  },
  retryPill: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 10,
  },
  closedFooter: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    paddingVertical: 16,
    paddingHorizontal: 16,
    borderTopWidth: StyleSheet.hairlineWidth,
  },
  composer: {
    flexDirection: 'row',
    alignItems: 'flex-end',
    paddingHorizontal: 12,
    paddingVertical: 10,
    gap: 8,
    borderTopWidth: StyleSheet.hairlineWidth,
  },
  stickerToggle: {
    width: 48,
    height: 48,
    alignItems: 'center',
    justifyContent: 'center',
  },
  composerInput: {
    flex: 1,
    borderWidth: 1,
    paddingHorizontal: 14,
    paddingVertical: 10,
    maxHeight: 112,
  },
  sendButton: {
    width: 48,
    height: 48,
    alignItems: 'center',
    justifyContent: 'center',
  },
});
