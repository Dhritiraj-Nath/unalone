import React, { useState } from 'react';
import {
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
import { PillButton } from '../components/PillButton';
import { SafetyActionSheet } from '../components/SafetyActionSheet';
import { StatusBadge } from '../components/StatusBadge';
import { WarmCard } from '../components/WarmCard';
import { useApp } from '../context/AppContext';
import { useTheme } from '../hooks/useTheme';
import { RootStackParamList } from '../navigation/types';
import { PublicUser } from '../types/unalone';

type Props = NativeStackScreenProps<RootStackParamList, 'MeetupDetails'>;

export function MeetupDetailsScreen({ route, navigation }: Props) {
  const { meetupId } = route.params;
  const {
    meetups,
    user,
    preview,
    joinMeetup,
    requestToJoin,
    cancelJoinRequest,
  } = useApp();
  const theme = useTheme(preview.themeOverride);

  const meetup = meetups.find((m) => m.id === meetupId);
  const [introNote, setIntroNote] = useState('');
  const [notice, setNotice] = useState<string | null>(null);
  const [safetyTarget, setSafetyTarget] = useState<PublicUser | null>(null);

  if (!meetup) {
    return (
      <SafeAreaView
        style={[styles.safe, { backgroundColor: theme.colors.background }]}
      >
        <View style={[styles.center, { padding: theme.spacing.md }]}>
          <Text style={[theme.typography.sectionTitle, { color: theme.colors.text }]}>
            Meetup not found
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

  const isMember =
    meetup.membership_status === 'creator' || meetup.membership_status === 'joined';
  const isCreator = meetup.membership_status === 'creator';
  const isPending = meetup.membership_status === 'pending';
  const isRejected = meetup.membership_status === 'rejected';
  const isClosed = meetup.status === 'closed';
  const spotsLeft = Math.max(0, meetup.max_capacity - meetup.participant_count);
  const isFull = spotsLeft === 0 && !isMember && !isClosed;

  const handleJoin = () => {
    setNotice(null);
    const res = joinMeetup(meetup.id);
    if (!res.ok) {
      setNotice(res.error ?? 'Could not join right now.');
      return;
    }
    navigation.replace('MeetupRoom', { meetupId: meetup.id });
  };

  const handleRequest = () => {
    setNotice(null);
    const res = requestToJoin(meetup.id, introNote);
    if (!res.ok) {
      setNotice(res.error ?? 'Could not send request right now.');
      return;
    }
    setIntroNote('');
    setNotice('Request sent. The host will let you know when there’s a spot.');
  };

  const handleCancelRequest = () => {
    cancelJoinRequest(meetup.id);
    setNotice('Your join request has been cancelled.');
  };

  const renderPrimaryAction = () => {
    if (isMember) {
      return (
        <PillButton
          label={isClosed ? 'View closed room' : 'Open meetup room'}
          iconName="chatbubble-ellipses-outline"
          onPress={() => navigation.navigate('MeetupRoom', { meetupId: meetup.id })}
          fullWidth
        />
      );
    }

    if (isClosed) {
      return (
        <View>
          <Text
            style={[
              theme.typography.caption,
              { color: theme.colors.textSecondary, marginBottom: theme.spacing.xs, textAlign: 'center' },
            ]}
          >
            This meetup is closed and not accepting new members.
          </Text>
          <PillButton label="Closed" disabled onPress={() => undefined} fullWidth />
        </View>
      );
    }

    if (isRejected) {
      return (
        <WarmCard muted>
          <View style={styles.rowCenter}>
            <Ionicons
              name="information-circle-outline"
              size={20}
              color={theme.colors.dangerText}
              style={{ marginRight: 8 }}
            />
            <Text style={[theme.typography.body, styles.flex, { color: theme.colors.text }]}>
              The host couldn’t add you this time.
            </Text>
          </View>
        </WarmCard>
      );
    }

    if (isPending) {
      return (
        <View>
          <WarmCard muted style={{ marginBottom: theme.spacing.sm }}>
            <View style={styles.rowCenter}>
              <Ionicons
                name="time-outline"
                size={20}
                color={theme.colors.warningText}
                style={{ marginRight: 8 }}
              />
              <Text style={[theme.typography.body, styles.flex, { color: theme.colors.text }]}>
                Request sent. You’ll get chat access and the exact venue once the host accepts.
              </Text>
            </View>
          </WarmCard>
          <PillButton
            label="Cancel request"
            variant="outline"
            onPress={handleCancelRequest}
            fullWidth
          />
        </View>
      );
    }

    if (isFull) {
      return (
        <View>
          <Text
            style={[
              theme.typography.body,
              { color: theme.colors.textSecondary, textAlign: 'center', marginBottom: theme.spacing.xs },
            ]}
          >
            This meetup is full
          </Text>
          <PillButton
            label="Full"
            disabled
            onPress={() => undefined}
            fullWidth
          />
        </View>
      );
    }

    if (meetup.mode === 'open') {
      return (
        <PillButton
          label="Join meetup"
          iconName="enter-outline"
          onPress={handleJoin}
          fullWidth
        />
      );
    }

    return (
      <View>
        <Text
          style={[
            theme.typography.caption,
            { color: theme.colors.textSecondary, marginBottom: theme.spacing.tight },
          ]}
        >
          Short intro for the host (optional)
        </Text>
        <TextInput
          value={introNote}
          onChangeText={setIntroNote}
          placeholder="Say a quick hello…"
          placeholderTextColor={theme.colors.textSecondary}
          multiline
          style={[
            theme.typography.body,
            styles.noteInput,
            {
              color: theme.colors.text,
              backgroundColor: theme.colors.card,
              borderColor: theme.colors.border,
              borderRadius: theme.radii.input,
              marginBottom: theme.spacing.sm,
            },
          ]}
          accessibilityLabel="Optional message for host"
        />
        <PillButton
          label="Request to join"
          iconName="hand-left-outline"
          onPress={handleRequest}
          fullWidth
        />
      </View>
    );
  };

  return (
    <SafeAreaView
      style={[styles.safe, { backgroundColor: theme.colors.background }]}
      edges={['bottom']}
    >
      <ScrollView
        contentContainerStyle={[styles.scroll, { padding: theme.spacing.sm }]}
        keyboardShouldPersistTaps="handled"
      >
        <View style={styles.badges}>
          {isClosed ? <StatusBadge kind="closed" /> : <StatusBadge kind={meetup.mode} />}
          {isCreator ? <StatusBadge kind="hosting" /> : null}
          {!isCreator && meetup.membership_status === 'joined' ? (
            <StatusBadge kind="joined" />
          ) : null}
          {isPending ? <StatusBadge kind="pending" /> : null}
          {isFull ? <StatusBadge kind="full" /> : null}
          {isRejected ? <StatusBadge kind="rejected" /> : null}
        </View>

        <Text
          style={[
            theme.typography.screenTitle,
            { color: theme.colors.text, marginTop: theme.spacing.xs },
          ]}
        >
          {meetup.title}
        </Text>

        <Text
          style={[
            theme.typography.caption,
            { color: theme.colors.textSecondary, marginTop: theme.spacing.tight },
          ]}
        >
          {meetup.activity_category}
          {meetup.start_time ? ` · ${meetup.start_time}` : ''}
        </Text>

        {notice ? (
          <WarmCard
            muted
            style={{ marginTop: theme.spacing.sm }}
            accessibilityLabel={notice}
          >
            <Text style={[theme.typography.body, { color: theme.colors.text }]}>
              {notice}
            </Text>
          </WarmCard>
        ) : null}

        {/* About card */}
        <WarmCard style={{ marginTop: theme.spacing.sm }}>
          <Text style={[theme.typography.sectionTitle, { color: theme.colors.text }]}>
            About this meetup
          </Text>
          <Text
            style={[
              theme.typography.body,
              { color: theme.colors.textSecondary, marginTop: theme.spacing.xs },
            ]}
          >
            {meetup.description}
          </Text>

          <View
            style={[
              styles.divider,
              { backgroundColor: theme.colors.border, marginVertical: theme.spacing.sm },
            ]}
          />

          <View style={styles.infoRow}>
            <Ionicons name="people-outline" size={20} color={theme.colors.accent} style={styles.infoIcon} />
            <Text style={[theme.typography.body, { color: theme.colors.text }]}>
              {meetup.participant_count} / {meetup.max_capacity} people
              {!isClosed && spotsLeft > 0
                ? ` (${spotsLeft} ${spotsLeft === 1 ? 'spot' : 'spots'} left)`
                : ''}
            </Text>
          </View>

          {meetup.languages.length > 0 ? (
            <View style={[styles.infoRow, { marginTop: theme.spacing.xs }]}>
              <Ionicons name="globe-outline" size={20} color={theme.colors.accent} style={styles.infoIcon} />
              <Text style={[theme.typography.body, { color: theme.colors.text }]}>
                {meetup.languages.join(', ')}
              </Text>
            </View>
          ) : null}
        </WarmCard>

        {/* Location & privacy card */}
        <WarmCard style={{ marginTop: theme.spacing.sm }}>
          <Text style={[theme.typography.sectionTitle, { color: theme.colors.text }]}>
            Where
          </Text>
          <View style={[styles.infoRow, { marginTop: theme.spacing.xs }]}>
            <Ionicons name="location-outline" size={20} color={theme.colors.accent} style={styles.infoIcon} />
            <View style={styles.flex}>
              <Text style={[theme.typography.body, { color: theme.colors.text }]}>
                {isMember && meetup.exact_venue
                  ? meetup.exact_venue.name
                  : meetup.approximate_area}
              </Text>
              {isMember && meetup.exact_venue ? (
                <>
                  <Text
                    style={[
                      theme.typography.caption,
                      { color: theme.colors.textSecondary, marginTop: 2 },
                    ]}
                  >
                    {meetup.exact_venue.address}
                  </Text>
                  {meetup.exact_venue.note ? (
                    <Text
                      style={[
                        theme.typography.caption,
                        { color: theme.colors.textSecondary, marginTop: 2 },
                      ]}
                    >
                      Tip: {meetup.exact_venue.note}
                    </Text>
                  ) : null}
                </>
              ) : null}
            </View>
          </View>

          {!isMember ? (
            <View
              style={[
                styles.privacyBanner,
                {
                  backgroundColor: theme.colors.accentSoft,
                  borderRadius: theme.radii.input,
                  marginTop: theme.spacing.sm,
                },
              ]}
            >
              <Ionicons
                name="shield-checkmark-outline"
                size={18}
                color={theme.colors.accent}
                style={{ marginRight: 8 }}
              />
              <Text style={[theme.typography.caption, styles.flex, { color: theme.colors.text }]}>
                Exact venue shown after you join.
              </Text>
            </View>
          ) : null}
        </WarmCard>

        {/* Host card with Report / Block access */}
        <WarmCard style={{ marginTop: theme.spacing.sm }}>
          <View style={styles.hostHeader}>
            <View
              style={[
                styles.avatar,
                { backgroundColor: theme.colors.accentSoft },
              ]}
              accessibilityElementsHidden
              importantForAccessibility="no"
            >
              <Text style={[theme.typography.label, { color: theme.colors.accent }]}>
                {meetup.creator.initials}
              </Text>
            </View>
            <View style={styles.flex}>
              <Text style={[theme.typography.label, { color: theme.colors.text }]}>
                Hosted by {meetup.creator.display_name}
              </Text>
              {meetup.creator.bio ? (
                <Text
                  style={[
                    theme.typography.caption,
                    { color: theme.colors.textSecondary, marginTop: 2 },
                  ]}
                >
                  {meetup.creator.bio}
                </Text>
              ) : null}
            </View>
            {meetup.creator.id !== user?.id ? (
              <Pressable
                onPress={() => setSafetyTarget(meetup.creator)}
                accessibilityRole="button"
                accessibilityLabel={`Report or block ${meetup.creator.display_name}`}
                style={styles.safetyIconButton}
              >
                <Ionicons name="ellipsis-horizontal" size={22} color={theme.colors.textSecondary} />
              </Pressable>
            ) : null}
          </View>
        </WarmCard>

        <View style={{ marginTop: theme.spacing.md }}>
          {renderPrimaryAction()}
        </View>
      </ScrollView>

      <SafetyActionSheet
        visible={safetyTarget !== null}
        targetUser={safetyTarget}
        meetupId={meetup.id}
        targetType="user"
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
  scroll: { paddingBottom: 32 },
  badges: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
  },
  divider: {
    height: StyleSheet.hairlineWidth,
  },
  infoRow: {
    flexDirection: 'row',
    alignItems: 'flex-start',
  },
  infoIcon: {
    marginRight: 10,
    marginTop: 2,
  },
  privacyBanner: {
    flexDirection: 'row',
    alignItems: 'center',
    padding: 12,
  },
  hostHeader: {
    flexDirection: 'row',
    alignItems: 'flex-start',
  },
  avatar: {
    width: 44,
    height: 44,
    borderRadius: 22,
    alignItems: 'center',
    justifyContent: 'center',
    marginRight: 12,
  },
  safetyIconButton: {
    minWidth: 48,
    minHeight: 48,
    alignItems: 'center',
    justifyContent: 'center',
    marginRight: -8,
    marginTop: -8,
  },
  rowCenter: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  noteInput: {
    borderWidth: 1,
    paddingHorizontal: 14,
    paddingVertical: 10,
    minHeight: 72,
    textAlignVertical: 'top',
  },
});
