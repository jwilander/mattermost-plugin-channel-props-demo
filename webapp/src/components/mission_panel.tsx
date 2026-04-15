// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import manifest from 'manifest';
import React, {useCallback, useEffect, useState} from 'react';
import {connect} from 'react-redux';

import type {Channel} from '@mattermost/types/channels';
import type {GlobalState} from '@mattermost/types/store';

import {getCurrentChannel} from 'mattermost-redux/selectors/entities/channels';
import {getConfig} from 'mattermost-redux/selectors/entities/general';

export type MissionStateInfo = {
    state: string;
    mission_number: string;
    operation_name: string;
    op_channel_id: string;
    op_channel_slug: string;
};

export type MissionChannelPayload = MissionStateInfo & {
    editable: boolean;
    state_options?: string[];
};

const defaultStateOptions = ['Planning', 'In Progress', 'Complete', 'Aborted'];

type OwnProps = Record<string, never>;

type Props = OwnProps & {
    siteURL: string;
    channel?: Channel | null;
};

export const wsEventName = `custom_${manifest.id}_mission_state_updated`;

// Mattermost only sets Mattermost-User-Id on plugin HTTP requests after CSRF checks
// for cookie-based sessions on mutating methods (see channels/app/plugin_requests.go).
const headerRequestedWith = 'X-Requested-With';
const headerCsrf = 'X-CSRF-Token';
const valueXMLHttpRequest = 'XMLHttpRequest';

function getCSRFFromCookie(): string {
    if (typeof document === 'undefined' || !document.cookie) {
        return '';
    }
    for (const part of document.cookie.split(';')) {
        const cookie = part.trim();
        if (cookie.startsWith('MMCSRF=')) {
            return cookie.slice('MMCSRF='.length);
        }
    }
    return '';
}

/** Same headers the web app Client4 uses for authenticated plugin routes. */
function pluginAuthHeaders(method: string): Headers {
    const headers = new Headers();
    headers.set(headerRequestedWith, valueXMLHttpRequest);
    const m = method.toUpperCase();
    if (m !== 'GET' && m !== 'HEAD') {
        const csrf = getCSRFFromCookie();
        if (csrf) {
            headers.set(headerCsrf, csrf);
        }
    }
    return headers;
}

function fetchPlugin(url: string, init: RequestInit = {}): Promise<Response> {
    const method = String(init.method || 'GET');
    const headers = pluginAuthHeaders(method);
    if (init.headers) {
        new Headers(init.headers).forEach((value, key) => {
            headers.set(key, value);
        });
    }
    return fetch(url, {
        ...init,
        method,
        credentials: init.credentials ?? 'include',
        headers,
    });
}

const emptyMission: MissionStateInfo = {
    state: '',
    mission_number: '',
    operation_name: '',
    op_channel_id: '',
    op_channel_slug: '',
};

const panelStyle: React.CSSProperties = {
    position: 'fixed',
    right: '12px',
    bottom: '12px',
    zIndex: 1200,
    maxWidth: '380px',
    padding: '12px 14px',
    borderRadius: '4px',
    boxShadow: '0 2px 6px rgba(0,0,0,0.2)',
    fontSize: '12px',
    lineHeight: 1.45,
    background: 'var(--center-channel-bg)',
    color: 'var(--center-channel-color)',
    border: '1px solid rgba(127,127,127,0.25)',
};

const labelStyle: React.CSSProperties = {display: 'block', opacity: 0.85, marginBottom: '2px', fontSize: '11px'};
const inputStyle: React.CSSProperties = {
    width: '100%',
    marginBottom: '8px',
    fontSize: '12px',
    padding: '4px 6px',
    boxSizing: 'border-box',
};

function MissionPanelInner(props: Props) {
    const {siteURL, channel} = props;
    const [open, setOpen] = useState(true);
    const [loading, setLoading] = useState(false);
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [payload, setPayload] = useState<MissionChannelPayload | null>(null);
    const [draft, setDraft] = useState<MissionStateInfo>(emptyMission);

    const load = useCallback(async () => {
        if (!channel?.id || !siteURL) {
            setPayload(null);
            setDraft(emptyMission);
            return;
        }
        setLoading(true);
        setError(null);
        const base = siteURL.replace(/\/$/, '');
        const url = `${base}/plugins/${manifest.id}/api/v1/mission-state/${channel.id}`;
        try {
            const res = await fetchPlugin(url, {method: 'GET'});
            if (!res.ok) {
                setError(`HTTP ${res.status}`);
                setPayload(null);
                return;
            }
            const data = (await res.json()) as MissionChannelPayload;
            setPayload(data);
            setDraft({
                state: data.state,
                mission_number: data.mission_number,
                operation_name: data.operation_name,
                op_channel_id: data.op_channel_id,
                op_channel_slug: data.op_channel_slug,
            });
        } catch (e) {
            setError(e instanceof Error ? e.message : 'request failed');
            setPayload(null);
        } finally {
            setLoading(false);
        }
    }, [channel?.id, siteURL]);

    const save = useCallback(async () => {
        if (!channel?.id || !siteURL || !payload?.editable) {
            return;
        }
        setSaving(true);
        setError(null);
        const base = siteURL.replace(/\/$/, '');
        const url = `${base}/plugins/${manifest.id}/api/v1/mission-state/${channel.id}`;
        try {
            const res = await fetchPlugin(url, {
                method: 'PUT',
                headers: {'Content-Type': 'application/json'},
                body: JSON.stringify(draft),
            });
            if (!res.ok) {
                const t = await res.text();
                setError(t || `HTTP ${res.status}`);
                return;
            }
            const data = (await res.json()) as MissionChannelPayload;
            setPayload(data);
            setDraft({
                state: data.state,
                mission_number: data.mission_number,
                operation_name: data.operation_name,
                op_channel_id: data.op_channel_id,
                op_channel_slug: data.op_channel_slug,
            });
        } catch (e) {
            setError(e instanceof Error ? e.message : 'save failed');
        } finally {
            setSaving(false);
        }
    }, [channel?.id, siteURL, draft, payload?.editable]);

    useEffect(() => {
        load().catch(() => {});
    }, [load]);

    useEffect(() => {
        const onOpen = () => setOpen(true);
        const onWs = (ev: Event) => {
            const ce = ev as CustomEvent<{channel_id?: string}>;
            const wid = ce.detail?.channel_id;
            if (wid && channel?.id && wid === channel.id) {
                load().catch(() => {});
            }
        };
        window.addEventListener('channel-mission-demo:open', onOpen);
        window.addEventListener('channel-mission-demo:ws', onWs);
        return () => {
            window.removeEventListener('channel-mission-demo:open', onOpen);
            window.removeEventListener('channel-mission-demo:ws', onWs);
        };
    }, [load, channel?.id]);

    if (!open) {
        return null;
    }

    const title = 'Mission (PSA demo)';
    const closeLabel = 'Close';
    const noChannel = 'No channel selected.';
    const loadingLabel = 'Loading…';
    const refreshLabel = 'Refresh';
    const saveLabel = 'Save';
    const readOnlyHint = 'Each value is stored in its own PSA text field for this channel.';
    const editHint = 'You can manage channel properties: edit fields and save.';

    const setField = (key: keyof MissionStateInfo, value: string) => {
        setDraft((d) => ({...d, [key]: value}));
    };

    return (
        <div style={panelStyle}>
            <div style={{display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '6px'}}>
                <strong>{title}</strong>
                <button
                    type='button'
                    className='btn btn-tertiary btn-sm'
                    onClick={() => setOpen(false)}
                    style={{fontSize: '11px'}}
                >
                    {closeLabel}
                </button>
            </div>
            {!channel?.id && <div>{noChannel}</div>}
            {channel?.id && loading && <div>{loadingLabel}</div>}
            {channel?.id && error && <div style={{color: 'var(--error-text)', marginBottom: '8px'}}>{error}</div>}
            {channel?.id && !loading && payload && !payload.editable && (
                <div style={{marginBottom: '8px', opacity: 0.9}}>{readOnlyHint}</div>
            )}
            {channel?.id && !loading && payload && payload.editable && (
                <div style={{marginBottom: '8px', opacity: 0.9}}>{editHint}</div>
            )}
            {channel?.id && !loading && payload && !payload.editable && (
                <dl style={{margin: 0}}>
                    <dt style={{opacity: 0.75}}>{'State'}</dt>
                    <dd style={{margin: '0 0 6px 0'}}>{payload.state || '—'}</dd>
                    <dt style={{opacity: 0.75}}>{'Mission #'}</dt>
                    <dd style={{margin: '0 0 6px 0'}}>{payload.mission_number || '—'}</dd>
                    <dt style={{opacity: 0.75}}>{'Operation name'}</dt>
                    <dd style={{margin: '0 0 6px 0'}}>{payload.operation_name || '—'}</dd>
                    <dt style={{opacity: 0.75}}>{'Op channel ID'}</dt>
                    <dd style={{margin: '0 0 6px 0'}}>{payload.op_channel_id || '—'}</dd>
                    <dt style={{opacity: 0.75}}>{'Op channel slug'}</dt>
                    <dd style={{margin: 0}}>{payload.op_channel_slug || '—'}</dd>
                </dl>
            )}
            {channel?.id && !loading && payload && payload.editable && (
                <form
                    onSubmit={(e) => {
                        e.preventDefault();
                        save().catch(() => {});
                    }}
                >
                    <label style={labelStyle}>{'State'}</label>
                    <select
                        style={inputStyle}
                        className='form-control'
                        value={draft.state}
                        onChange={(e) => setField('state', e.target.value)}
                    >
                        <option value=''>{'(none)'}</option>
                        {(payload.state_options?.length ? payload.state_options : defaultStateOptions).map((opt) => (
                            <option
                                key={opt}
                                value={opt}
                            >
                                {opt}
                            </option>
                        ))}
                    </select>
                    <label style={labelStyle}>{'Mission #'}</label>
                    <input
                        style={inputStyle}
                        className='form-control'
                        value={draft.mission_number}
                        onChange={(e) => setField('mission_number', e.target.value)}
                    />
                    <label style={labelStyle}>{'Operation name'}</label>
                    <input
                        style={inputStyle}
                        className='form-control'
                        value={draft.operation_name}
                        onChange={(e) => setField('operation_name', e.target.value)}
                    />
                    <label style={labelStyle}>{'Op channel ID'}</label>
                    <input
                        style={inputStyle}
                        className='form-control'
                        value={draft.op_channel_id}
                        onChange={(e) => setField('op_channel_id', e.target.value)}
                    />
                    <label style={labelStyle}>{'Op channel slug'}</label>
                    <input
                        style={inputStyle}
                        className='form-control'
                        value={draft.op_channel_slug}
                        onChange={(e) => setField('op_channel_slug', e.target.value)}
                    />
                    <button
                        type='submit'
                        className='btn btn-primary btn-sm'
                        disabled={saving}
                        style={{fontSize: '11px', marginRight: '6px'}}
                    >
                        {saveLabel}
                    </button>
                </form>
            )}
            {channel?.id && (
                <div style={{marginTop: '8px'}}>
                    <button
                        type='button'
                        className='btn btn-secondary btn-sm'
                        onClick={() => {
                            load().catch(() => {});
                        }}
                        style={{fontSize: '11px'}}
                    >
                        {refreshLabel}
                    </button>
                </div>
            )}
        </div>
    );
}

function mapStateToProps(state: GlobalState) {
    const cfg = getConfig(state);
    return {
        siteURL: cfg.SiteURL || '',
        channel: getCurrentChannel(state),
    };
}

const MissionPanel = connect(mapStateToProps)(MissionPanelInner);

export {MissionPanel};
