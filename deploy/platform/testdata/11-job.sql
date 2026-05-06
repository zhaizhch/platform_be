-- 任务1(RUNNING)
INSERT INTO jobs (id, name, owner_id, queue_id, queue_name, project_id, organization_id, cluster_id, workload_type, 
workload_id, priority, created_at, updated_at, deleted_at, state, state_reason, state_message, 
ready_replicas, replica_status, started_at, finished_at, latest_op_id, k8s_objects, job_quota_request_detail)
 VALUES (
    '019a5d88-2a83-786c-bca8-e5ad25296bb9', 
    'job1',
    5, 
    '4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0', 
    'queue112',
    'b2c3d4e5-f6a7-4891-bcde-f23456789012', 
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 
    '00000000-0000-0000-0000-000000000000', 
    'TRAINING', 
    '019a5d88-2a83-786c-bca8-e5ad25296bb9', 
    'high', 
    '2025-11-07 08:56:52.390591+00', 
    '2025-11-07 09:00:53.824811+00', 
    NULL, 
    'RUNNING', 
    '', 
    '', 
    0,
    '{}', 
    '2025-11-07 08:57:00.683322+00', 
    NULL, 
    '019a5d88-69a0-75ca-bf75-aa211a72d70d', 
    '[{"Type": "PYTORCH_JOB", "IsCrucial": true, "K8sObjectBytes": "eyJraW5kIjoiUHlUb3JjaEpvYiIsImFwaVZlcnNpb24iOiJrdWJlZmxvdy5vcmcvdjEiLCJtZXRhZGF0YSI6eyJuYW1lIjoidHJhaW4tMDE5YTVkODgtMmE4My03ODZjLWJjYTgtZTVhZDI1Mjk2YmI5IiwibmFtZXNwYWNlIjoiZGV2IiwibGFiZWxzIjp7ImFpcGlsb3Qtcm9sZSI6InRyYWluLXdvcmtsb2FkIiwiYWlwaWxvdC5ianVjaS5pby9pZCI6IjAxOWE1ZDg4LTJhODMtNzg2Yy1iY2E4LWU1YWQyNTI5NmJiOSIsImFpcGlsb3QuYmp1Y2kuaW8vcHJvamVjdCI6ImIyYzNkNGU1LWY2YTctNDg5MS1iY2RlLWYyMzQ1Njc4OTAxMiIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS1uYW1lIjoiIiwiYWlwaWxvdC5ianVjaS5pby9ydW50aW1lLXR5cGUiOiJUUkFJTklORyIsImFpcGlsb3QuYmp1Y2kuaW8vdHJhaW4tZnJhbWV3b3JrIjoiUHlUb3JjaEpvYiIsImFpcGlsb3QuYmp1Y2kuaW8vdXNlciI6IjUifX0sInNwZWMiOnsicnVuUG9saWN5Ijp7InNjaGVkdWxpbmdQb2xpY3kiOnsicXVldWUiOiJjM2Q0ZTVmNi1hN2I4LTQ5MDEtY2RlZi0zNDU2Nzg5MDEyMzQifX0sInB5dG9yY2hSZXBsaWNhU3BlY3MiOnsiTWFzdGVyIjpudWxsLCJXb3JrZXIiOnsicmVwbGljYXMiOjEsInRlbXBsYXRlIjp7Im1ldGFkYXRhIjp7ImxhYmVscyI6eyJhaXBpbG90LXJvbGUiOiJ0cmFpbi13b3JrbG9hZCIsImFpcGlsb3QuYmp1Y2kuaW8vaWQiOiIwMTlhNWQ4OC0yYTgzLTc4NmMtYmNhOC1lNWFkMjUyOTZiYjkiLCJhaXBpbG90LmJqdWNpLmlvL3Byb2plY3QiOiJiMmMzZDRlNS1mNmE3LTQ4OTEtYmNkZS1mMjM0NTY3ODkwMTIiLCJhaXBpbG90LmJqdWNpLmlvL3J1bnRpbWUtbmFtZSI6IiIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS10eXBlIjoiVFJBSU5JTkciLCJhaXBpbG90LmJqdWNpLmlvL3RyYWluLWZyYW1ld29yayI6IlB5VG9yY2hKb2IiLCJhaXBpbG90LmJqdWNpLmlvL3VzZXIiOiI1In19LCJzcGVjIjp7InZvbHVtZXMiOlt7Im5hbWUiOiJhaXBpbG90LXRvb2xzIiwiZW1wdHlEaXIiOnt9fSx7Im5hbWUiOiJ0bXAtdm9sdW1lIiwiZW1wdHlEaXIiOnt9fSx7Im5hbWUiOiJkc2htIiwiZW1wdHlEaXIiOnsibWVkaXVtIjoiTWVtb3J5In19XSwiaW5pdENvbnRhaW5lcnMiOlt7Im5hbWUiOiJpbnN0YWxsIiwiaW1hZ2UiOiJodWIuYmp1Y2kuaW8vYWktcGxhdGZvcm0vYWlwaWxvdC13b3JrZXI6Mi4wLjAtYW1kNjQiLCJjb21tYW5kIjpbInNoIiwiLWMiLCJjZCAke0RMX1RPUF9ESVI6LS9vcHQvdWNpL2FpLXBsYXRmb3JtfTsgY3AgLXJmIGxhdW5jaGVyIHNpdGUtcGFja2FnZXMgL2FpcGlsb3QtdG9vbHMvIl0sInJlc291cmNlcyI6e30sInZvbHVtZU1vdW50cyI6W3sibmFtZSI6ImFpcGlsb3QtdG9vbHMiLCJtb3VudFBhdGgiOiIvYWlwaWxvdC10b29scy8ifV0sImltYWdlUHVsbFBvbGljeSI6IkFsd2F5cyJ9XSwiY29udGFpbmVycyI6W3sibmFtZSI6InB5dG9yY2giLCJpbWFnZSI6Imh1Yi5ianVjaS5pby9haXBpbG90LXJ1bnRpbWUtZGwtcnQyNS4xLXB5My4xMjoxLjYuMC1hbWQ2NCIsImNvbW1hbmQiOlsic2xlZXAgMjQwIl0sImVudiI6W3sibmFtZSI6IkRMX1VTRVJfQ01EIiwidmFsdWUiOiJzbGVlcCAyNDAifSx7Im5hbWUiOiJETF9UUkFJTl9DT0RFIiwidmFsdWUiOiJCVUlMVElOLVRSQUlOSU5HIn0seyJuYW1lIjoiRExfSk9CX1BBUkFNUyIsInZhbHVlIjoiZXlKa1lYUmhjMlYwY3lJNmUzMHNJbkJ5WlhSeVlXbHVYMjF2WkdWc0lqcDdmWDA9In0seyJuYW1lIjoiRExfSk9CX1JPTEUiLCJ2YWx1ZSI6IldvcmtlciJ9LHsibmFtZSI6IkRMX01FVFJJQ1NfU1ZDX1VSTCIsInZhbHVlIjoiL2FwaS92Mi9tZXRyaWNzIn0seyJuYW1lIjoiRExfU0lfTU5UUEFUSCIsInZhbHVlIjoiL2V0Yy9haXBpbG90L3RyYWluLXNlY3VyaXR5In0seyJuYW1lIjoiRExfV09SS19ESVIiLCJ2YWx1ZSI6Ii93b3Jrc3BhY2UvdGVzdHVzZXItMy8wMTlhNWQ4OC0yYTgzLTc4NmMtYmNhOC1lNWFkMjUyOTZiYjkvIn1dLCJyZXNvdXJjZXMiOnsibGltaXRzIjp7ImNwdSI6IjE0MDBtIiwibWVtb3J5IjoiMUdpIn0sInJlcXVlc3RzIjp7ImNwdSI6IjE0MDBtIiwibWVtb3J5IjoiMUdpIn19LCJ2b2x1bWVNb3VudHMiOlt7Im5hbWUiOiJkc2htIiwibW91bnRQYXRoIjoiL2Rldi9zaG0ifSx7Im5hbWUiOiJhaXBpbG90LXRvb2xzIiwibW91bnRQYXRoIjoiL29wdC91Y2kvYWktcGxhdGZvcm0ifSx7Im5hbWUiOiJ0bXAtdm9sdW1lIiwibW91bnRQYXRoIjoiL3RtcCJ9XX1dLCJzZXJ2aWNlQWNjb3VudE5hbWUiOiJkZWZhdWx0IiwiYXV0b21vdW50U2VydmljZUFjY291bnRUb2tlbiI6ZmFsc2UsInNjaGVkdWxlck5hbWUiOiJ2b2xjYW5vIn19LCJyZXN0YXJ0UG9saWN5IjoiT25GYWlsdXJlIn19fSwic3RhdHVzIjp7fX0="}]'::jsonb,
    '{"job_id": "019a5d88-2a83-786c-bca8-e5ad25296bb9", "priority": "high", "queue_id": "4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0", "quota_items": [{"replica": 1, "priority": "high", "cpu_cores": 1, "host_mem_mib": 1024, "machine_model": "V100-1", "accelerator_count": 1}, {"replica": 0, "priority": "high", "cpu_cores": 30, "host_mem_mib": 8192, "machine_model": "V100-1", "accelerator_count": 1}], "storage_quota_usages": null}'::jsonb
) ON CONFLICT (id) DO NOTHING;
INSERT INTO job_operations (id, job_id, created_at, updated_at, deleted_at, phase, phase_reason,
 phase_message, executed, scheduled, scheduled_at, executed_at, description, type, k8s_objects, 
 job_quota_request_detail) 
 VALUES (
    '019a5d88-69a0-75ca-bf75-aa211a72d70d', 
    '019a5d88-2a83-786c-bca8-e5ad25296bb9', 
    '2025-11-07 08:56:52.384399+00', 
    '2025-11-07 09:00:53.804276+00', 
    NULL, 
    'OP_SUCCEEDED', 
    '', 
    '', 
    true, 
    true, 
    '2025-11-07 08:57:00.683322+00', 
    '2025-11-07 08:57:00.712845+00', 
    '', 
    'START', 
    '[{"Type": "PYTORCH_JOB", "IsCrucial": true, "K8sObjectBytes": "eyJraW5kIjoiUHlUb3JjaEpvYiIsImFwaVZlcnNpb24iOiJrdWJlZmxvdy5vcmcvdjEiLCJtZXRhZGF0YSI6eyJuYW1lIjoidHJhaW4tMDE5YTVkODgtMmE4My03ODZjLWJjYTgtZTVhZDI1Mjk2YmI5IiwibmFtZXNwYWNlIjoiZGV2IiwibGFiZWxzIjp7ImFpcGlsb3Qtcm9sZSI6InRyYWluLXdvcmtsb2FkIiwiYWlwaWxvdC5ianVjaS5pby9pZCI6IjAxOWE1ZDg4LTJhODMtNzg2Yy1iY2E4LWU1YWQyNTI5NmJiOSIsImFpcGlsb3QuYmp1Y2kuaW8vcHJvamVjdCI6ImIyYzNkNGU1LWY2YTctNDg5MS1iY2RlLWYyMzQ1Njc4OTAxMiIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS1uYW1lIjoiIiwiYWlwaWxvdC5ianVjaS5pby9ydW50aW1lLXR5cGUiOiJUUkFJTklORyIsImFpcGlsb3QuYmp1Y2kuaW8vdHJhaW4tZnJhbWV3b3JrIjoiUHlUb3JjaEpvYiIsImFpcGlsb3QuYmp1Y2kuaW8vdXNlciI6IjUifX0sInNwZWMiOnsicnVuUG9saWN5Ijp7InNjaGVkdWxpbmdQb2xpY3kiOnsicXVldWUiOiJjM2Q0ZTVmNi1hN2I4LTQ5MDEtY2RlZi0zNDU2Nzg5MDEyMzQifX0sInB5dG9yY2hSZXBsaWNhU3BlY3MiOnsiTWFzdGVyIjpudWxsLCJXb3JrZXIiOnsicmVwbGljYXMiOjEsInRlbXBsYXRlIjp7Im1ldGFkYXRhIjp7ImxhYmVscyI6eyJhaXBpbG90LXJvbGUiOiJ0cmFpbi13b3JrbG9hZCIsImFpcGlsb3QuYmp1Y2kuaW8vaWQiOiIwMTlhNWQ4OC0yYTgzLTc4NmMtYmNhOC1lNWFkMjUyOTZiYjkiLCJhaXBpbG90LmJqdWNpLmlvL3Byb2plY3QiOiJiMmMzZDRlNS1mNmE3LTQ4OTEtYmNkZS1mMjM0NTY3ODkwMTIiLCJhaXBpbG90LmJqdWNpLmlvL3J1bnRpbWUtbmFtZSI6IiIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS10eXBlIjoiVFJBSU5JTkciLCJhaXBpbG90LmJqdWNpLmlvL3RyYWluLWZyYW1ld29yayI6IlB5VG9yY2hKb2IiLCJhaXBpbG90LmJqdWNpLmlvL3VzZXIiOiI1In19LCJzcGVjIjp7InZvbHVtZXMiOlt7Im5hbWUiOiJhaXBpbG90LXRvb2xzIiwiZW1wdHlEaXIiOnt9fSx7Im5hbWUiOiJ0bXAtdm9sdW1lIiwiZW1wdHlEaXIiOnt9fSx7Im5hbWUiOiJkc2htIiwiZW1wdHlEaXIiOnsibWVkaXVtIjoiTWVtb3J5In19XSwiaW5pdENvbnRhaW5lcnMiOlt7Im5hbWUiOiJpbnN0YWxsIiwiaW1hZ2UiOiJodWIuYmp1Y2kuaW8vYWktcGxhdGZvcm0vYWlwaWxvdC13b3JrZXI6Mi4wLjAtYW1kNjQiLCJjb21tYW5kIjpbInNoIiwiLWMiLCJjZCAke0RMX1RPUF9ESVI6LS9vcHQvdWNpL2FpLXBsYXRmb3JtfTsgY3AgLXJmIGxhdW5jaGVyIHNpdGUtcGFja2FnZXMgL2FpcGlsb3QtdG9vbHMvIl0sInJlc291cmNlcyI6e30sInZvbHVtZU1vdW50cyI6W3sibmFtZSI6ImFpcGlsb3QtdG9vbHMiLCJtb3VudFBhdGgiOiIvYWlwaWxvdC10b29scy8ifV0sImltYWdlUHVsbFBvbGljeSI6IkFsd2F5cyJ9XSwiY29udGFpbmVycyI6W3sibmFtZSI6InB5dG9yY2giLCJpbWFnZSI6Imh1Yi5ianVjaS5pby9haXBpbG90LXJ1bnRpbWUtZGwtcnQyNS4xLXB5My4xMjoxLjYuMC1hbWQ2NCIsImNvbW1hbmQiOlsic2xlZXAgMjQwIl0sImVudiI6W3sibmFtZSI6IkRMX1VTRVJfQ01EIiwidmFsdWUiOiJzbGVlcCAyNDAifSx7Im5hbWUiOiJETF9UUkFJTl9DT0RFIiwidmFsdWUiOiJCVUlMVElOLVRSQUlOSU5HIn0seyJuYW1lIjoiRExfSk9CX1BBUkFNUyIsInZhbHVlIjoiZXlKa1lYUmhjMlYwY3lJNmUzMHNJbkJ5WlhSeVlXbHVYMjF2WkdWc0lqcDdmWDA9In0seyJuYW1lIjoiRExfSk9CX1JPTEUiLCJ2YWx1ZSI6IldvcmtlciJ9LHsibmFtZSI6IkRMX01FVFJJQ1NfU1ZDX1VSTCIsInZhbHVlIjoiL2FwaS92Mi9tZXRyaWNzIn0seyJuYW1lIjoiRExfU0lfTU5UUEFUSCIsInZhbHVlIjoiL2V0Yy9haXBpbG90L3RyYWluLXNlY3VyaXR5In0seyJuYW1lIjoiRExfV09SS19ESVIiLCJ2YWx1ZSI6Ii93b3Jrc3BhY2UvdGVzdHVzZXItMy8wMTlhNWQ4OC0yYTgzLTc4NmMtYmNhOC1lNWFkMjUyOTZiYjkvIn1dLCJyZXNvdXJjZXMiOnsibGltaXRzIjp7ImNwdSI6IjE0MDBtIiwibWVtb3J5IjoiMUdpIn0sInJlcXVlc3RzIjp7ImNwdSI6IjE0MDBtIiwibWVtb3J5IjoiMUdpIn19LCJ2b2x1bWVNb3VudHMiOlt7Im5hbWUiOiJkc2htIiwibW91bnRQYXRoIjoiL2Rldi9zaG0ifSx7Im5hbWUiOiJhaXBpbG90LXRvb2xzIiwibW91bnRQYXRoIjoiL29wdC91Y2kvYWktcGxhdGZvcm0ifSx7Im5hbWUiOiJ0bXAtdm9sdW1lIiwibW91bnRQYXRoIjoiL3RtcCJ9XX1dLCJzZXJ2aWNlQWNjb3VudE5hbWUiOiJkZWZhdWx0IiwiYXV0b21vdW50U2VydmljZUFjY291bnRUb2tlbiI6ZmFsc2UsInNjaGVkdWxlck5hbWUiOiJ2b2xjYW5vIn19LCJyZXN0YXJ0UG9saWN5IjoiT25GYWlsdXJlIn19fSwic3RhdHVzIjp7fX0="}]'::jsonb,
    '{"job_id": "019a5d88-2a83-786c-bca8-e5ad25296bb9", "priority": "high", "queue_id": "4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0", "quota_items": [{"replica": 1, "priority": "high", "cpu_cores": 1, "host_mem_mib": 1024, "machine_model": "V100-1", "accelerator_count": 1}, {"replica": 0, "priority": "high", "cpu_cores": 30, "host_mem_mib": 8192, "machine_model": "V100-1", "accelerator_count": 1}], "storage_quota_usages": null}'::jsonb
) ON CONFLICT (id) DO NOTHING;
INSERT INTO job_pods (id, name, job_id, workload_type, workload_id, created_at, updated_at, deleted_at, state, state_reason, containers) 
VALUES (
    '019a5d88-8e11-7ae4-b0f9-1ebc8f35376e', 
    'train-019a5d88-2a83-786c-bca8-e5ad25296bb9-worker-0', 
    '019a5d88-2a83-786c-bca8-e5ad25296bb9', 
    'TRAINING', 
    '019a5d88-2a83-786c-bca8-e5ad25296bb9', 
    '2025-11-07 08:57:01.714977+00', 
    '2025-11-07 09:00:53.841868+00', 
    NULL, 
    'POD_STARTING', 
    '',
    '[{"ID": "containerd://968030b99bc69f4c2dd5ef215c4273f0c1acbb394bcc3a9ef398b76098e8ea76", "Name": "agent"}]'
) ON CONFLICT (id) DO NOTHING;
INSERT INTO job_resource_relations (id, job_id, resource_id, version_id, resource_type, model_type, owner_type, created_at, updated_at, deleted_at)
VALUES (
    '019b39ab-f915-771e-b5fc-6a2e70b6c832',
    '019a5d88-2a83-786c-bca8-e5ad25296bb9',
    'd4e5f6a7-b8c9-4012-d3e4-f5a6b7c8d9e1',
    'c6d7e8f9-a0b1-2345-6789-012345678914',
    'DATASET',
    NULL,
    NULL,
    '2025-11-07 08:57:01.714977+00', 
    '2025-11-07 09:00:53.841868+00',
    NULL
) ON CONFLICT (id) DO NOTHING;

-- 任务2(STOPPED)
INSERT INTO jobs (id, name, owner_id, queue_id, queue_name, project_id, organization_id, cluster_id, workload_type, 
workload_id, priority, created_at, updated_at, deleted_at, state, state_reason, state_message, 
ready_replicas, replica_status, started_at, finished_at, latest_op_id, k8s_objects, job_quota_request_detail)
VALUES (
    '019a5dad-96b2-7673-9692-079f29bb9ca2', 
    'job2',
    5, 
    '4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0', 
    'queue112',
    'b2c3d4e5-f6a7-4891-bcde-f23456789012', 
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 
    '00000000-0000-0000-0000-000000000000', 
    'TRAINING', 
    '019a5dad-96b2-7673-9692-079f29bb9ca2', 
    'high', 
    '2025-11-07 09:37:36.901958+00', 
    '2025-11-07 09:43:09.181476+00', 
    NULL, 
    'STOPPED', 
    '', 
    '', 
    0,
    '{}', 
    '2025-11-07 09:37:37.504545+00', 
    '2025-11-07 09:43:09.180999+00', 
    '019a5db2-c860-7ef3-8610-6defc75bc3f8', 
    '[{"Type": "PYTORCH_JOB", "IsCrucial": true, "K8sObjectBytes": "eyJraW5kIjoiUHlUb3JjaEpvYiIsImFwaVZlcnNpb24iOiJrdWJlZmxvdy5vcmcvdjEiLCJtZXRhZGF0YSI6eyJuYW1lIjoidHJhaW4tMDE5YTVkYWQtOTZiMi03NjczLTk2OTItMDc5ZjI5YmI5Y2EyIiwibmFtZXNwYWNlIjoiZGV2IiwibGFiZWxzIjp7ImFpcGlsb3Qtcm9sZSI6InRyYWluLXdvcmtsb2FkIiwiYWlwaWxvdC5ianVjaS5pby9pZCI6IjAxOWE1ZGFkLTk2YjItNzY3My05NjkyLTA3OWYyOWJiOWNhMiIsImFpcGlsb3QuYmp1Y2kuaW8vcHJvamVjdCI6ImIyYzNkNGU1LWY2YTctNDg5MS1iY2RlLWYyMzQ1Njc4OTAxMiIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS1uYW1lIjoiIiwiYWlwaWxvdC5ianVjaS5pby9ydW50aW1lLXR5cGUiOiJUUkFJTklORyIsImFpcGlsb3QuYmp1Y2kuaW8vdHJhaW4tZnJhbWV3b3JrIjoiUHlUb3JjaEpvYiIsImFpcGlsb3QuYmp1Y2kuaW8vdXNlciI6IjUifX0sInNwZWMiOnsicnVuUG9saWN5Ijp7InNjaGVkdWxpbmdQb2xpY3kiOnsicXVldWUiOiJjM2Q0ZTVmNi1hN2I4LTQ5MDEtY2RlZi0zNDU2Nzg5MDEyMzQifX0sInB5dG9yY2hSZXBsaWNhU3BlY3MiOnsiTWFzdGVyIjpudWxsLCJXb3JrZXIiOnsicmVwbGljYXMiOjEsInRlbXBsYXRlIjp7Im1ldGFkYXRhIjp7ImxhYmVscyI6eyJhaXBpbG90LXJvbGUiOiJ0cmFpbi13b3JrbG9hZCIsImFpcGlsb3QuYmp1Y2kuaW8vaWQiOiIwMTlhNWRhZC05NmIyLTc2NzMtOTY5Mi0wNzlmMjliYjljYTIiLCJhaXBpbG90LmJqdWNpLmlvL3Byb2plY3QiOiJiMmMzZDRlNS1mNmE3LTQ4OTEtYmNkZS1mMjM0NTY3ODkwMTIiLCJhaXBpbG90LmJqdWNpLmlvL3J1bnRpbWUtbmFtZSI6IiIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS10eXBlIjoiVFJBSU5JTkciLCJhaXBpbG90LmJqdWNpLmlvL3RyYWluLWZyYW1ld29yayI6IlB5VG9yY2hKb2IiLCJhaXBpbG90LmJqdWNpLmlvL3VzZXIiOiI1In19LCJzcGVjIjp7InZvbHVtZXMiOlt7Im5hbWUiOiJhaXBpbG90LXRvb2xzIiwiZW1wdHlEaXIiOnt9fSx7Im5hbWUiOiJ0bXAtdm9sdW1lIiwiZW1wdHlEaXIiOnt9fSx7Im5hbWUiOiJkc2htIiwiZW1wdHlEaXIiOnsibWVkaXVtIjoiTWVtb3J5In19XSwiaW5pdENvbnRhaW5lcnMiOlt7Im5hbWUiOiJpbnN0YWxsIiwiaW1hZ2UiOiJodWIuYmp1Y2kuaW8vYWktcGxhdGZvcm0vYWlwaWxvdC13b3JrZXI6Mi4wLjAtYW1kNjQiLCJjb21tYW5kIjpbInNoIiwiLWMiLCJjZCAke0RMX1RPUF9ESVI6LS9vcHQvdWNpL2FpLXBsYXRmb3JtfTsgY3AgLXJmIGxhdW5jaGVyIHNpdGUtcGFja2FnZXMgL2FpcGlsb3QtdG9vbHMvIl0sInJlc291cmNlcyI6e30sInZvbHVtZU1vdW50cyI6W3sibmFtZSI6ImFpcGlsb3QtdG9vbHMiLCJtb3VudFBhdGgiOiIvYWlwaWxvdC10b29scy8ifV0sImltYWdlUHVsbFBvbGljeSI6IkFsd2F5cyJ9XSwiY29udGFpbmVycyI6W3sibmFtZSI6InB5dG9yY2giLCJpbWFnZSI6Imh1Yi5ianVjaS5pby9haS1wbGF0Zm9ybS9haXBpbG90LXJ1bnRpbWUtdmxsbS1jcHUtcnQyNS4xLXB5My4xMjoxLjYuMC1hbWQ2NCIsImNvbW1hbmQiOlsic2xlZXAgMjQwIl0sImVudiI6W3sibmFtZSI6IkRMX1VTRVJfQ01EIiwidmFsdWUiOiJzbGVlcCAyNDAifSx7Im5hbWUiOiJETF9UUkFJTl9DT0RFIiwidmFsdWUiOiJCVUlMVElOLVRSQUlOSU5HIn0seyJuYW1lIjoiRExfSk9CX1BBUkFNUyIsInZhbHVlIjoiZXlKa1lYUmhjMlYwY3lJNmUzMHNJbkJ5WlhSeVlXbHVYMjF2WkdWc0lqcDdmWDA9In0seyJuYW1lIjoiRExfSk9CX1JPTEUiLCJ2YWx1ZSI6IldvcmtlciJ9LHsibmFtZSI6IkRMX01FVFJJQ1NfU1ZDX1VSTCIsInZhbHVlIjoiL2FwaS92Mi9tZXRyaWNzIn0seyJuYW1lIjoiRExfU0lfTU5UUEFUSCIsInZhbHVlIjoiL2V0Yy9haXBpbG90L3RyYWluLXNlY3VyaXR5In0seyJuYW1lIjoiRExfV09SS19ESVIiLCJ2YWx1ZSI6Ii93b3Jrc3BhY2UvdGVzdHVzZXItMy8wMTlhNWRhZC05NmIyLTc2NzMtOTY5Mi0wNzlmMjliYjljYTIvIn1dLCJyZXNvdXJjZXMiOnsibGltaXRzIjp7ImNwdSI6IjE0MDBtIiwibWVtb3J5IjoiMUdpIn0sInJlcXVlc3RzIjp7ImNwdSI6IjE0MDBtIiwibWVtb3J5IjoiMUdpIn19LCJ2b2x1bWVNb3VudHMiOlt7Im5hbWUiOiJkc2htIiwibW91bnRQYXRoIjoiL2Rldi9zaG0ifSx7Im5hbWUiOiJhaXBpbG90LXRvb2xzIiwibW91bnRQYXRoIjoiL29wdC91Y2kvYWktcGxhdGZvcm0ifSx7Im5hbWUiOiJ0bXAtdm9sdW1lIiwibW91bnRQYXRoIjoiL3RtcCJ9XX1dLCJzZXJ2aWNlQWNjb3VudE5hbWUiOiJkZWZhdWx0IiwiYXV0b21vdW50U2VydmljZUFjY291bnRUb2tlbiI6ZmFsc2UsInNjaGVkdWxlck5hbWUiOiJ2b2xjYW5vIn19LCJyZXN0YXJ0UG9saWN5IjoiT25GYWlsdXJlIn19fSwic3RhdHVzIjp7fX0="}]'::jsonb,
    '{"job_id": "019a5dad-96b2-7673-9692-079f29bb9ca2", "priority": "high", "queue_id": "4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0", "quota_items": [{"replica": 1, "priority": "high", "cpu_cores": 1, "host_mem_mib": 1024, "machine_model": "V100-1", "accelerator_count": 1}, {"replica": 0, "priority": "high", "cpu_cores": 30, "host_mem_mib": 8192, "machine_model": "V100-1", "accelerator_count": 1}], "storage_quota_usages": null}'::jsonb
) ON CONFLICT (id) DO NOTHING;
INSERT INTO job_operations (id, job_id, created_at, updated_at, deleted_at, phase, phase_reason,
 phase_message, executed, scheduled, scheduled_at, executed_at, description, type, k8s_objects, 
 job_quota_request_detail) 
 VALUES (
    '019a5dad-b681-7dac-a52b-aab95beca58e', 
    '019a5dad-96b2-7673-9692-079f29bb9ca2', 
    '2025-11-07 09:37:36.897931+00', 
    '2025-11-07 09:38:24.273088+00', 
    NULL, 
    'OP_SUCCEEDED', 
    '', 
    '', 
    true,
    true, 
    '2025-11-07 09:37:37.504545+00', 
    '2025-11-07 09:37:37.536754+00', 
    '', 
    'START', 
    '[{"Type": "PYTORCH_JOB", "IsCrucial": true, "K8sObjectBytes": "eyJraW5kIjoiUHlUb3JjaEpvYiIsImFwaVZlcnNpb24iOiJrdWJlZmxvdy5vcmcvdjEiLCJtZXRhZGF0YSI6eyJuYW1lIjoidHJhaW4tMDE5YTVkYWQtOTZiMi03NjczLTk2OTItMDc5ZjI5YmI5Y2EyIiwibmFtZXNwYWNlIjoiZGV2IiwibGFiZWxzIjp7ImFpcGlsb3Qtcm9sZSI6InRyYWluLXdvcmtsb2FkIiwiYWlwaWxvdC5ianVjaS5pby9pZCI6IjAxOWE1ZGFkLTk2YjItNzY3My05NjkyLTA3OWYyOWJiOWNhMiIsImFpcGlsb3QuYmp1Y2kuaW8vcHJvamVjdCI6ImIyYzNkNGU1LWY2YTctNDg5MS1iY2RlLWYyMzQ1Njc4OTAxMiIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS1uYW1lIjoiIiwiYWlwaWxvdC5ianVjaS5pby9ydW50aW1lLXR5cGUiOiJUUkFJTklORyIsImFpcGlsb3QuYmp1Y2kuaW8vdHJhaW4tZnJhbWV3b3JrIjoiUHlUb3JjaEpvYiIsImFpcGlsb3QuYmp1Y2kuaW8vdXNlciI6IjUifX0sInNwZWMiOnsicnVuUG9saWN5Ijp7InNjaGVkdWxpbmdQb2xpY3kiOnsicXVldWUiOiJjM2Q0ZTVmNi1hN2I4LTQ5MDEtY2RlZi0zNDU2Nzg5MDEyMzQifX0sInB5dG9yY2hSZXBsaWNhU3BlY3MiOnsiTWFzdGVyIjpudWxsLCJXb3JrZXIiOnsicmVwbGljYXMiOjEsInRlbXBsYXRlIjp7Im1ldGFkYXRhIjp7ImxhYmVscyI6eyJhaXBpbG90LXJvbGUiOiJ0cmFpbi13b3JrbG9hZCIsImFpcGlsb3QuYmp1Y2kuaW8vaWQiOiIwMTlhNWRhZC05NmIyLTc2NzMtOTY5Mi0wNzlmMjliYjljYTIiLCJhaXBpbG90LmJqdWNpLmlvL3Byb2plY3QiOiJiMmMzZDRlNS1mNmE3LTQ4OTEtYmNkZS1mMjM0NTY3ODkwMTIiLCJhaXBpbG90LmJqdWNpLmlvL3J1bnRpbWUtbmFtZSI6IiIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS10eXBlIjoiVFJBSU5JTkciLCJhaXBpbG90LmJqdWNpLmlvL3RyYWluLWZyYW1ld29yayI6IlB5VG9yY2hKb2IiLCJhaXBpbG90LmJqdWNpLmlvL3VzZXIiOiI1In19LCJzcGVjIjp7InZvbHVtZXMiOlt7Im5hbWUiOiJhaXBpbG90LXRvb2xzIiwiZW1wdHlEaXIiOnt9fSx7Im5hbWUiOiJ0bXAtdm9sdW1lIiwiZW1wdHlEaXIiOnt9fSx7Im5hbWUiOiJkc2htIiwiZW1wdHlEaXIiOnsibWVkaXVtIjoiTWVtb3J5In19XSwiaW5pdENvbnRhaW5lcnMiOlt7Im5hbWUiOiJpbnN0YWxsIiwiaW1hZ2UiOiJodWIuYmp1Y2kuaW8vYWktcGxhdGZvcm0vYWlwaWxvdC13b3JrZXI6Mi4wLjAtYW1kNjQiLCJjb21tYW5kIjpbInNoIiwiLWMiLCJjZCAke0RMX1RPUF9ESVI6LS9vcHQvdWNpL2FpLXBsYXRmb3JtfTsgY3AgLXJmIGxhdW5jaGVyIHNpdGUtcGFja2FnZXMgL2FpcGlsb3QtdG9vbHMvIl0sInJlc291cmNlcyI6e30sInZvbHVtZU1vdW50cyI6W3sibmFtZSI6ImFpcGlsb3QtdG9vbHMiLCJtb3VudFBhdGgiOiIvYWlwaWxvdC10b29scy8ifV0sImltYWdlUHVsbFBvbGljeSI6IkFsd2F5cyJ9XSwiY29udGFpbmVycyI6W3sibmFtZSI6InB5dG9yY2giLCJpbWFnZSI6Imh1Yi5ianVjaS5pby9haS1wbGF0Zm9ybS9haXBpbG90LXJ1bnRpbWUtdmxsbS1jcHUtcnQyNS4xLXB5My4xMjoxLjYuMC1hbWQ2NCIsImNvbW1hbmQiOlsic2xlZXAgMjQwIl0sImVudiI6W3sibmFtZSI6IkRMX1VTRVJfQ01EIiwidmFsdWUiOiJzbGVlcCAyNDAifSx7Im5hbWUiOiJETF9UUkFJTl9DT0RFIiwidmFsdWUiOiJCVUlMVElOLVRSQUlOSU5HIn0seyJuYW1lIjoiRExfSk9CX1BBUkFNUyIsInZhbHVlIjoiZXlKa1lYUmhjMlYwY3lJNmUzMHNJbkJ5WlhSeVlXbHVYMjF2WkdWc0lqcDdmWDA9In0seyJuYW1lIjoiRExfSk9CX1JPTEUiLCJ2YWx1ZSI6IldvcmtlciJ9LHsibmFtZSI6IkRMX01FVFJJQ1NfU1ZDX1VSTCIsInZhbHVlIjoiL2FwaS92Mi9tZXRyaWNzIn0seyJuYW1lIjoiRExfU0lfTU5UUEFUSCIsInZhbHVlIjoiL2V0Yy9haXBpbG90L3RyYWluLXNlY3VyaXR5In0seyJuYW1lIjoiRExfV09SS19ESVIiLCJ2YWx1ZSI6Ii93b3Jrc3BhY2UvdGVzdHVzZXItMy8wMTlhNWRhZC05NmIyLTc2NzMtOTY5Mi0wNzlmMjliYjljYTIvIn1dLCJyZXNvdXJjZXMiOnsibGltaXRzIjp7ImNwdSI6IjE0MDBtIiwibWVtb3J5IjoiMUdpIn0sInJlcXVlc3RzIjp7ImNwdSI6IjE0MDBtIiwibWVtb3J5IjoiMUdpIn19LCJ2b2x1bWVNb3VudHMiOlt7Im5hbWUiOiJkc2htIiwibW91bnRQYXRoIjoiL2Rldi9zaG0ifSx7Im5hbWUiOiJhaXBpbG90LXRvb2xzIiwibW91bnRQYXRoIjoiL29wdC91Y2kvYWktcGxhdGZvcm0ifSx7Im5hbWUiOiJ0bXAtdm9sdW1lIiwibW91bnRQYXRoIjoiL3RtcCJ9XX1dLCJzZXJ2aWNlQWNjb3VudE5hbWUiOiJkZWZhdWx0IiwiYXV0b21vdW50U2VydmljZUFjY291bnRUb2tlbiI6ZmFsc2UsInNjaGVkdWxlck5hbWUiOiJ2b2xjYW5vIn19LCJyZXN0YXJ0UG9saWN5IjoiT25GYWlsdXJlIn19fSwic3RhdHVzIjp7fX0="}]'::jsonb, 
    '{"job_id": "019a5dad-96b2-7673-9692-079f29bb9ca2", "priority": "high", "queue_id": "4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0", "quota_items": [{"replica": 1, "priority": "high", "cpu_cores": 1, "host_mem_mib": 1024, "machine_model": "V100-1", "accelerator_count": 1}, {"replica": 0, "priority": "high", "cpu_cores": 30, "host_mem_mib": 8192, "machine_model": "V100-1", "accelerator_count": 1}], "storage_quota_usages": null}'::jsonb
 ) ON CONFLICT (id) DO NOTHING;
INSERT INTO job_operations (id, job_id, created_at, updated_at, deleted_at, phase, phase_reason,
 phase_message, executed, scheduled, scheduled_at, executed_at, description, type, k8s_objects, 
 job_quota_request_detail) 
VALUES (
    '019a5db2-c860-7ef3-8610-6defc75bc3f8', 
    '019a5dad-96b2-7673-9692-079f29bb9ca2', 
    '2025-11-07 09:43:09.153074+00', 
    '2025-11-07 09:43:09.183936+00', 
    NULL, 
    'OP_SUCCEEDED', 
    '', 
    '', 
    true, 
    true, 
    '2025-11-07 09:43:09.180999+00', 
    '2025-11-07 09:43:09.170379+00', 
    '', 
    'STOP', 
    NULL, 
    '{"job_id": "", "priority": "", "queue_id": "", "quota_items": null, "storage_quota_usages": null}'::jsonb
) ON CONFLICT (id) DO NOTHING;

-- 任务3(INFER, RUNNING)
INSERT INTO jobs (id, name, owner_id, queue_id, queue_name, project_id, organization_id, cluster_id, workload_type, workload_id, 
priority, created_at, updated_at, deleted_at, state, state_reason, state_message, ready_replicas, replica_status, 
started_at, finished_at, latest_op_id, k8s_objects, job_quota_request_detail) 
VALUES (
    '019a6b67-4733-7194-8591-ec405bb4bcd9', 
    'job3',
    6,
    '4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0', 
    'queue112',
    'b2c3d4e5-f6a7-4891-bcde-f23456789012', 
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 
    '00000000-0000-0000-0000-000000000000', 
    'INFER', 
    '019a6b67-3750-7cda-b233-0734c9006899', 
    'low', 
    '2025-11-10 01:33:11.974538+00', 
    '2025-11-10 01:33:12.422844+00', 
    NULL, 
    'RUNNING', 
    '', 
    '', 
    0,
    '{}', 
    '2025-11-10 01:33:12.392514+00', 
    NULL, 
    '019a6b65-4b9d-75fd-977f-4e05539fed56', 
    '[{"Type": "DEPLOYMENT", "IsCrucial": true, "K8sObjectBytes": "eyJraW5kIjoiRGVwbG95bWVudCIsImFwaVZlcnNpb24iOiJhcHBzL3YxIiwibWV0YWRhdGEiOnsibmFtZSI6InNlcnZpbmctMjAyNTExMTAwMTM1MjEtMDE5YTZiNjctMzc1MC03Y2RhLWIyMzMtMDczNGM5MDA2ODk5IiwibGFiZWxzIjp7ImFpcGlsb3QuYmp1Y2kuaW8vZXBvY2giOiIxIiwiYWlwaWxvdC5ianVjaS5pby9pZCI6IjAxOWE2YjY3LTM3NTAtN2NkYS1iMjMzLTA3MzRjOTAwNjg5OSIsImFpcGlsb3QuYmp1Y2kuaW8vcHJvamVjdCI6ImY2YTdiOGM5LWQwZTEtNGYyMy1hYmNkLWVmMTIzNDU2Nzg5MCIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS1uYW1lIjoicnQyNS4yLXB5My4xMi1pbmZlciIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS10eXBlIjoiZGwtaW5mZXJlbmNlIiwiYWlwaWxvdC5ianVjaS5pby91c2VyIjoiNiIsIm1vZGVsLmFpYnJpeC5haS9lbmdpbmUiOiJ2bGxtIiwibW9kZWwuYWlicml4LmFpL25hbWUiOiJjaGF0Z2xtMy0zMmItYzkwMDY4OTkiLCJtb2RlbC5haWJyaXguYWkvcG9ydCI6IjgwMDAifX0sInNwZWMiOnsicmVwbGljYXMiOjEsInNlbGVjdG9yIjp7Im1hdGNoTGFiZWxzIjp7ImFpcGlsb3QuYmp1Y2kuaW8vaWQiOiIwMTlhNmI2Ny0zNzUwLTdjZGEtYjIzMy0wNzM0YzkwMDY4OTkiLCJhaXBpbG90LmJqdWNpLmlvL3Byb2plY3QiOiJmNmE3YjhjOS1kMGUxLTRmMjMtYWJjZC1lZjEyMzQ1Njc4OTAiLCJhaXBpbG90LmJqdWNpLmlvL3J1bnRpbWUtdHlwZSI6ImRsLWluZmVyZW5jZSIsImFpcGlsb3QuYmp1Y2kuaW8vdXNlciI6IjYiLCJtb2RlbC5haWJyaXguYWkvbmFtZSI6ImNoYXRnbG0zLTMyYi1jOTAwNjg5OSJ9fSwidGVtcGxhdGUiOnsibWV0YWRhdGEiOnsibGFiZWxzIjp7ImFpcGlsb3QuYmp1Y2kuaW8vaWQiOiIwMTlhNmI2Ny0zNzUwLTdjZGEtYjIzMy0wNzM0YzkwMDY4OTkiLCJhaXBpbG90LmJqdWNpLmlvL3Byb2plY3QiOiJmNmE3YjhjOS1kMGUxLTRmMjMtYWJjZC1lZjEyMzQ1Njc4OTAiLCJhaXBpbG90LmJqdWNpLmlvL3J1bnRpbWUtdHlwZSI6ImRsLWluZmVyZW5jZSIsImFpcGlsb3QuYmp1Y2kuaW8vdXNlciI6IjYiLCJtb2RlbC5haWJyaXguYWkvbmFtZSI6ImNoYXRnbG0zLTMyYi1jOTAwNjg5OSJ9LCJhbm5vdGF0aW9ucyI6eyJzY2hlZHVsaW5nLnZvbGNhbm8uc2gvcXVldWUtbmFtZSI6IjVlNmY3YThiLTljMGQtNDEyMy1lNGY1LWE2YjdjOGQ5ZTBmMSJ9fSwic3BlYyI6eyJ2b2x1bWVzIjpbeyJuYW1lIjoiYWlwaWxvdC10b29scyIsImVtcHR5RGlyIjp7fX0seyJuYW1lIjoidG1wLXZvbHVtZSIsImVtcHR5RGlyIjp7fX0seyJuYW1lIjoiY2FjaGUtdm9sdW1lIiwiZW1wdHlEaXIiOnt9fSx7Im5hbWUiOiJtb2RlbCIsInBlcnNpc3RlbnRWb2x1bWVDbGFpbSI6eyJjbGFpbU5hbWUiOiJtb2RlbC1zdG9yYWdlIn19XSwiaW5pdENvbnRhaW5lcnMiOlt7Im5hbWUiOiJpbnN0YWxsIiwiaW1hZ2UiOiJodWIuYmp1Y2kuaW8vYWktcGxhdGZvcm0vYWlwaWxvdC13b3JrZXI6Mi4wLjAtYW1kNjQiLCJjb21tYW5kIjpbInNoIiwiLWMiLCJjZCAke0RMX1RPUF9ESVI6LS9vcHQvdWNpL2FpLXBsYXRmb3JtfTsgY3AgLXJmIGxhdW5jaGVyIHNpdGUtcGFja2FnZXMgL2FpcGlsb3QtdG9vbHMvIl0sInJlc291cmNlcyI6e30sInZvbHVtZU1vdW50cyI6W3sibmFtZSI6ImFpcGlsb3QtdG9vbHMiLCJtb3VudFBhdGgiOiIvYWlwaWxvdC10b29scy8ifV0sImltYWdlUHVsbFBvbGljeSI6IkFsd2F5cyJ9XSwiY29udGFpbmVycyI6W3sibmFtZSI6ImFnZW50IiwiaW1hZ2UiOiJodWIuYmp1Y2kuaW8vYWktcGxhdGZvcm0vYWlwaWxvdC1ydW50aW1lLXZsbG0tY3B1LXJ0MjUuMS1weTMuMTI6MS42LjAtYW1kNjQiLCJjb21tYW5kIjpbIi9vcHQvdWNpL2FpLXBsYXRmb3JtL2xhdW5jaGVyL2Rsc2Vydi5zaCJdLCJwb3J0cyI6W3siY29udGFpbmVyUG9ydCI6ODAwMCwicHJvdG9jb2wiOiJUQ1AifV0sImVudiI6W3sibmFtZSI6IkRMX1BST0pFQ1RfSUQiLCJ2YWx1ZUZyb20iOnsiZmllbGRSZWYiOnsiYXBpVmVyc2lvbiI6InYxIiwiZmllbGRQYXRoIjoibWV0YWRhdGEubGFiZWxzWydhaXBpbG90LmJqdWNpLmlvL3Byb2plY3QnXSJ9fX0seyJuYW1lIjoiRExfVVNFUl9JRCIsInZhbHVlRnJvbSI6eyJmaWVsZFJlZiI6eyJhcGlWZXJzaW9uIjoidjEiLCJmaWVsZFBhdGgiOiJtZXRhZGF0YS5sYWJlbHNbJ2FpcGlsb3QuYmp1Y2kuaW8vdXNlciddIn19fSx7Im5hbWUiOiJETF9JTkZFUl9JRCIsInZhbHVlRnJvbSI6eyJmaWVsZFJlZiI6eyJhcGlWZXJzaW9uIjoidjEiLCJmaWVsZFBhdGgiOiJtZXRhZGF0YS5sYWJlbHNbJ2FpcGlsb3QuYmp1Y2kuaW8vaWQnXSJ9fX0seyJuYW1lIjoiRExfTU9ERUxfSUQiLCJ2YWx1ZUZyb20iOnsiZmllbGRSZWYiOnsiYXBpVmVyc2lvbiI6InYxIiwiZmllbGRQYXRoIjoibWV0YWRhdGEubGFiZWxzWydtb2RlbC5haWJyaXguYWkvbmFtZSddIn19fSx7Im5hbWUiOiJETF9NT0RFTF9ESVIiLCJ2YWx1ZSI6Ii93b3Jrc3BhY2UvbW9kZWwifSx7Im5hbWUiOiJETF9JTkZFUl9CQUNLRU5EIiwidmFsdWUiOiJ2bGxtIn0seyJuYW1lIjoiRExfSU5GRVJfUEFSQU1TIiwidmFsdWUiOiJleUpqY0hVdGIyWm1iRzloWkMxbllpSTZNQ3dpWjNCMUxXMWxiVzl5ZVMxMWRHbHNhWHBoZEdsdmJpSTZNQzQ1TENKcmRpMWpZV05vWlMxa2RIbHdaU0k2SW1GMWRHOGlMQ0p0WVhndGJXOWtaV3d0YkdWdUlqb3lNRFE0TENKemQyRndMWE53WVdObElqbzBmUSJ9XSwicmVzb3VyY2VzIjp7ImxpbWl0cyI6eyJjcHUiOiIxIiwibWVtb3J5IjoiOEdpIn0sInJlcXVlc3RzIjp7ImNwdSI6IjEiLCJtZW1vcnkiOiI4R2kifX0sInZvbHVtZU1vdW50cyI6W3sibmFtZSI6ImFpcGlsb3QtdG9vbHMiLCJtb3VudFBhdGgiOiIvb3B0L3VjaS9haS1wbGF0Zm9ybSJ9LHsibmFtZSI6ImNhY2hlLXZvbHVtZSIsIm1vdW50UGF0aCI6Ii9yb290Ly5jYWNoZSJ9LHsibmFtZSI6InRtcC12b2x1bWUiLCJtb3VudFBhdGgiOiIvdG1wIn0seyJuYW1lIjoibW9kZWwiLCJtb3VudFBhdGgiOiIvd29ya3NwYWNlL21vZGVsIiwic3ViUGF0aCI6Im1vZGVscy9aaGlwdUFJX2NoYXRnbG0zLTMyYi92MS4wLjAifV0sImxpdmVuZXNzUHJvYmUiOnsiaHR0cEdldCI6eyJwYXRoIjoiL2hlYWx0aCIsInBvcnQiOjgwMDAsInNjaGVtZSI6IkhUVFAifSwidGltZW91dFNlY29uZHMiOjEsInBlcmlvZFNlY29uZHMiOjUsInN1Y2Nlc3NUaHJlc2hvbGQiOjEsImZhaWx1cmVUaHJlc2hvbGQiOjN9LCJyZWFkaW5lc3NQcm9iZSI6eyJodHRwR2V0Ijp7InBhdGgiOiIvaGVhbHRoIiwicG9ydCI6ODAwMCwic2NoZW1lIjoiSFRUUCJ9LCJ0aW1lb3V0U2Vjb25kcyI6MSwicGVyaW9kU2Vjb25kcyI6NSwic3VjY2Vzc1RocmVzaG9sZCI6MSwiZmFpbHVyZVRocmVzaG9sZCI6NX0sInN0YXJ0dXBQcm9iZSI6eyJodHRwR2V0Ijp7InBhdGgiOiIvaGVhbHRoIiwicG9ydCI6ODAwMCwic2NoZW1lIjoiSFRUUCJ9LCJ0aW1lb3V0U2Vjb25kcyI6MSwicGVyaW9kU2Vjb25kcyI6NSwic3VjY2Vzc1RocmVzaG9sZCI6MSwiZmFpbHVyZVRocmVzaG9sZCI6MzB9fV0sInNlcnZpY2VBY2NvdW50TmFtZSI6ImRlZmF1bHQiLCJhdXRvbW91bnRTZXJ2aWNlQWNjb3VudFRva2VuIjpmYWxzZSwic2NoZWR1bGVyTmFtZSI6InZvbGNhbm8ifX0sInN0cmF0ZWd5Ijp7fX0sInN0YXR1cyI6e319"}, {"Type": "SVC", "IsCrucial": false, "K8sObjectBytes": "eyJtZXRhZGF0YSI6eyJuYW1lIjoiY2hhdGdsbTMtMzJiLWM5MDA2ODk5IiwibGFiZWxzIjp7Im1vZGVsLmFpYnJpeC5haS9uYW1lIjoiY2hhdGdsbTMtMzJiLWM5MDA2ODk5IiwicHJvbWV0aGV1cy1kaXNjb3ZlcnkiOiJ0cnVlIn19LCJzcGVjIjp7InBvcnRzIjpbeyJuYW1lIjoic2VydmUiLCJwcm90b2NvbCI6IlRDUCIsInBvcnQiOjgwMDAsInRhcmdldFBvcnQiOjgwMDB9LHsibmFtZSI6Im1ldHJpY3MiLCJwcm90b2NvbCI6IlRDUCIsInBvcnQiOjgwODAsInRhcmdldFBvcnQiOjgwODB9XSwic2VsZWN0b3IiOnsibW9kZWwuYWlicml4LmFpL25hbWUiOiJjaGF0Z2xtMy0zMmItYzkwMDY4OTkifSwidHlwZSI6IkNsdXN0ZXJJUCJ9LCJzdGF0dXMiOnsibG9hZEJhbGFuY2VyIjp7fX19"}]'::jsonb, 
    '{"job_id": "019a6b67-4733-7194-8591-ec405bb4bcd9", "priority": "low", "queue_id": "5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1", "quota_items": [{"replica": 1, "priority": "low", "cpu_cores": 1, "host_mem_mib": 8192, "machine_model": "V100-1", "accelerator_count": 0}], "storage_quota_usages": null}'::jsonb
) ON CONFLICT (id) DO NOTHING;
INSERT INTO job_operations (id, job_id, created_at, updated_at, deleted_at, phase, 
phase_reason, phase_message, executed, scheduled, scheduled_at, executed_at, 
description, type, k8s_objects, job_quota_request_detail) 
VALUES (
    '019a6b65-4b9d-75fd-977f-4e05539fed56', 
    '019a6b67-4733-7194-8591-ec405bb4bcd9', 
    '2025-11-10 01:33:11.965436+00', 
    '2025-11-10 01:33:12.424563+00', 
    NULL, 
    'OP_SUCCEEDED', 
    '', 
    '', 
    true, 
    true, 
    '2025-11-10 01:33:12.392514+00', 
    '2025-11-10 01:33:12.422214+00', 
    '', 
    'START', 
    '[{"Type": "DEPLOYMENT", "IsCrucial": true, "K8sObjectBytes": "eyJraW5kIjoiRGVwbG95bWVudCIsImFwaVZlcnNpb24iOiJhcHBzL3YxIiwibWV0YWRhdGEiOnsibmFtZSI6InNlcnZpbmctMjAyNTExMTAwMTM1MjEtMDE5YTZiNjctMzc1MC03Y2RhLWIyMzMtMDczNGM5MDA2ODk5IiwibGFiZWxzIjp7ImFpcGlsb3QuYmp1Y2kuaW8vZXBvY2giOiIxIiwiYWlwaWxvdC5ianVjaS5pby9pZCI6IjAxOWE2YjY3LTM3NTAtN2NkYS1iMjMzLTA3MzRjOTAwNjg5OSIsImFpcGlsb3QuYmp1Y2kuaW8vcHJvamVjdCI6ImY2YTdiOGM5LWQwZTEtNGYyMy1hYmNkLWVmMTIzNDU2Nzg5MCIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS1uYW1lIjoicnQyNS4yLXB5My4xMi1pbmZlciIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS10eXBlIjoiZGwtaW5mZXJlbmNlIiwiYWlwaWxvdC5ianVjaS5pby91c2VyIjoiNiIsIm1vZGVsLmFpYnJpeC5haS9lbmdpbmUiOiJ2bGxtIiwibW9kZWwuYWlicml4LmFpL25hbWUiOiJjaGF0Z2xtMy0zMmItYzkwMDY4OTkiLCJtb2RlbC5haWJyaXguYWkvcG9ydCI6IjgwMDAifX0sInNwZWMiOnsicmVwbGljYXMiOjEsInNlbGVjdG9yIjp7Im1hdGNoTGFiZWxzIjp7ImFpcGlsb3QuYmp1Y2kuaW8vaWQiOiIwMTlhNmI2Ny0zNzUwLTdjZGEtYjIzMy0wNzM0YzkwMDY4OTkiLCJhaXBpbG90LmJqdWNpLmlvL3Byb2plY3QiOiJmNmE3YjhjOS1kMGUxLTRmMjMtYWJjZC1lZjEyMzQ1Njc4OTAiLCJhaXBpbG90LmJqdWNpLmlvL3J1bnRpbWUtdHlwZSI6ImRsLWluZmVyZW5jZSIsImFpcGlsb3QuYmp1Y2kuaW8vdXNlciI6IjYiLCJtb2RlbC5haWJyaXguYWkvbmFtZSI6ImNoYXRnbG0zLTMyYi1jOTAwNjg5OSJ9fSwidGVtcGxhdGUiOnsibWV0YWRhdGEiOnsibGFiZWxzIjp7ImFpcGlsb3QuYmp1Y2kuaW8vaWQiOiIwMTlhNmI2Ny0zNzUwLTdjZGEtYjIzMy0wNzM0YzkwMDY4OTkiLCJhaXBpbG90LmJqdWNpLmlvL3Byb2plY3QiOiJmNmE3YjhjOS1kMGUxLTRmMjMtYWJjZC1lZjEyMzQ1Njc4OTAiLCJhaXBpbG90LmJqdWNpLmlvL3J1bnRpbWUtdHlwZSI6ImRsLWluZmVyZW5jZSIsImFpcGlsb3QuYmp1Y2kuaW8vdXNlciI6IjYiLCJtb2RlbC5haWJyaXguYWkvbmFtZSI6ImNoYXRnbG0zLTMyYi1jOTAwNjg5OSJ9LCJhbm5vdGF0aW9ucyI6eyJzY2hlZHVsaW5nLnZvbGNhbm8uc2gvcXVldWUtbmFtZSI6IjVlNmY3YThiLTljMGQtNDEyMy1lNGY1LWE2YjdjOGQ5ZTBmMSJ9fSwic3BlYyI6eyJ2b2x1bWVzIjpbeyJuYW1lIjoiYWlwaWxvdC10b29scyIsImVtcHR5RGlyIjp7fX0seyJuYW1lIjoidG1wLXZvbHVtZSIsImVtcHR5RGlyIjp7fX0seyJuYW1lIjoiY2FjaGUtdm9sdW1lIiwiZW1wdHlEaXIiOnt9fSx7Im5hbWUiOiJtb2RlbCIsInBlcnNpc3RlbnRWb2x1bWVDbGFpbSI6eyJjbGFpbU5hbWUiOiJtb2RlbC1zdG9yYWdlIn19XSwiaW5pdENvbnRhaW5lcnMiOlt7Im5hbWUiOiJpbnN0YWxsIiwiaW1hZ2UiOiJodWIuYmp1Y2kuaW8vYWktcGxhdGZvcm0vYWlwaWxvdC13b3JrZXI6Mi4wLjAtYW1kNjQiLCJjb21tYW5kIjpbInNoIiwiLWMiLCJjZCAke0RMX1RPUF9ESVI6LS9vcHQvdWNpL2FpLXBsYXRmb3JtfTsgY3AgLXJmIGxhdW5jaGVyIHNpdGUtcGFja2FnZXMgL2FpcGlsb3QtdG9vbHMvIl0sInJlc291cmNlcyI6e30sInZvbHVtZU1vdW50cyI6W3sibmFtZSI6ImFpcGlsb3QtdG9vbHMiLCJtb3VudFBhdGgiOiIvYWlwaWxvdC10b29scy8ifV0sImltYWdlUHVsbFBvbGljeSI6IkFsd2F5cyJ9XSwiY29udGFpbmVycyI6W3sibmFtZSI6ImFnZW50IiwiaW1hZ2UiOiJodWIuYmp1Y2kuaW8vYWktcGxhdGZvcm0vYWlwaWxvdC1ydW50aW1lLXZsbG0tY3B1LXJ0MjUuMS1weTMuMTI6MS42LjAtYW1kNjQiLCJjb21tYW5kIjpbIi9vcHQvdWNpL2FpLXBsYXRmb3JtL2xhdW5jaGVyL2Rsc2Vydi5zaCJdLCJwb3J0cyI6W3siY29udGFpbmVyUG9ydCI6ODAwMCwicHJvdG9jb2wiOiJUQ1AifV0sImVudiI6W3sibmFtZSI6IkRMX1BST0pFQ1RfSUQiLCJ2YWx1ZUZyb20iOnsiZmllbGRSZWYiOnsiYXBpVmVyc2lvbiI6InYxIiwiZmllbGRQYXRoIjoibWV0YWRhdGEubGFiZWxzWydhaXBpbG90LmJqdWNpLmlvL3Byb2plY3QnXSJ9fX0seyJuYW1lIjoiRExfVVNFUl9JRCIsInZhbHVlRnJvbSI6eyJmaWVsZFJlZiI6eyJhcGlWZXJzaW9uIjoidjEiLCJmaWVsZFBhdGgiOiJtZXRhZGF0YS5sYWJlbHNbJ2FpcGlsb3QuYmp1Y2kuaW8vdXNlciddIn19fSx7Im5hbWUiOiJETF9JTkZFUl9JRCIsInZhbHVlRnJvbSI6eyJmaWVsZFJlZiI6eyJhcGlWZXJzaW9uIjoidjEiLCJmaWVsZFBhdGgiOiJtZXRhZGF0YS5sYWJlbHNbJ2FpcGlsb3QuYmp1Y2kuaW8vaWQnXSJ9fX0seyJuYW1lIjoiRExfTU9ERUxfSUQiLCJ2YWx1ZUZyb20iOnsiZmllbGRSZWYiOnsiYXBpVmVyc2lvbiI6InYxIiwiZmllbGRQYXRoIjoibWV0YWRhdGEubGFiZWxzWydtb2RlbC5haWJyaXguYWkvbmFtZSddIn19fSx7Im5hbWUiOiJETF9NT0RFTF9ESVIiLCJ2YWx1ZSI6Ii93b3Jrc3BhY2UvbW9kZWwifSx7Im5hbWUiOiJETF9JTkZFUl9CQUNLRU5EIiwidmFsdWUiOiJ2bGxtIn0seyJuYW1lIjoiRExfSU5GRVJfUEFSQU1TIiwidmFsdWUiOiJleUpqY0hVdGIyWm1iRzloWkMxbllpSTZNQ3dpWjNCMUxXMWxiVzl5ZVMxMWRHbHNhWHBoZEdsdmJpSTZNQzQ1TENKcmRpMWpZV05vWlMxa2RIbHdaU0k2SW1GMWRHOGlMQ0p0WVhndGJXOWtaV3d0YkdWdUlqb3lNRFE0TENKemQyRndMWE53WVdObElqbzBmUSJ9XSwicmVzb3VyY2VzIjp7ImxpbWl0cyI6eyJjcHUiOiIxIiwibWVtb3J5IjoiOEdpIn0sInJlcXVlc3RzIjp7ImNwdSI6IjEiLCJtZW1vcnkiOiI4R2kifX0sInZvbHVtZU1vdW50cyI6W3sibmFtZSI6ImFpcGlsb3QtdG9vbHMiLCJtb3VudFBhdGgiOiIvb3B0L3VjaS9haS1wbGF0Zm9ybSJ9LHsibmFtZSI6ImNhY2hlLXZvbHVtZSIsIm1vdW50UGF0aCI6Ii9yb290Ly5jYWNoZSJ9LHsibmFtZSI6InRtcC12b2x1bWUiLCJtb3VudFBhdGgiOiIvdG1wIn0seyJuYW1lIjoibW9kZWwiLCJtb3VudFBhdGgiOiIvd29ya3NwYWNlL21vZGVsIiwic3ViUGF0aCI6Im1vZGVscy9aaGlwdUFJX2NoYXRnbG0zLTMyYi92MS4wLjAifV0sImxpdmVuZXNzUHJvYmUiOnsiaHR0cEdldCI6eyJwYXRoIjoiL2hlYWx0aCIsInBvcnQiOjgwMDAsInNjaGVtZSI6IkhUVFAifSwidGltZW91dFNlY29uZHMiOjEsInBlcmlvZFNlY29uZHMiOjUsInN1Y2Nlc3NUaHJlc2hvbGQiOjEsImZhaWx1cmVUaHJlc2hvbGQiOjN9LCJyZWFkaW5lc3NQcm9iZSI6eyJodHRwR2V0Ijp7InBhdGgiOiIvaGVhbHRoIiwicG9ydCI6ODAwMCwic2NoZW1lIjoiSFRUUCJ9LCJ0aW1lb3V0U2Vjb25kcyI6MSwicGVyaW9kU2Vjb25kcyI6NSwic3VjY2Vzc1RocmVzaG9sZCI6MSwiZmFpbHVyZVRocmVzaG9sZCI6NX0sInN0YXJ0dXBQcm9iZSI6eyJodHRwR2V0Ijp7InBhdGgiOiIvaGVhbHRoIiwicG9ydCI6ODAwMCwic2NoZW1lIjoiSFRUUCJ9LCJ0aW1lb3V0U2Vjb25kcyI6MSwicGVyaW9kU2Vjb25kcyI6NSwic3VjY2Vzc1RocmVzaG9sZCI6MSwiZmFpbHVyZVRocmVzaG9sZCI6MzB9fV0sInNlcnZpY2VBY2NvdW50TmFtZSI6ImRlZmF1bHQiLCJhdXRvbW91bnRTZXJ2aWNlQWNjb3VudFRva2VuIjpmYWxzZSwic2NoZWR1bGVyTmFtZSI6InZvbGNhbm8ifX0sInN0cmF0ZWd5Ijp7fX0sInN0YXR1cyI6e319"}, {"Type": "SVC", "IsCrucial": false, "K8sObjectBytes": "eyJtZXRhZGF0YSI6eyJuYW1lIjoiY2hhdGdsbTMtMzJiLWM5MDA2ODk5IiwibGFiZWxzIjp7Im1vZGVsLmFpYnJpeC5haS9uYW1lIjoiY2hhdGdsbTMtMzJiLWM5MDA2ODk5IiwicHJvbWV0aGV1cy1kaXNjb3ZlcnkiOiJ0cnVlIn19LCJzcGVjIjp7InBvcnRzIjpbeyJuYW1lIjoic2VydmUiLCJwcm90b2NvbCI6IlRDUCIsInBvcnQiOjgwMDAsInRhcmdldFBvcnQiOjgwMDB9LHsibmFtZSI6Im1ldHJpY3MiLCJwcm90b2NvbCI6IlRDUCIsInBvcnQiOjgwODAsInRhcmdldFBvcnQiOjgwODB9XSwic2VsZWN0b3IiOnsibW9kZWwuYWlicml4LmFpL25hbWUiOiJjaGF0Z2xtMy0zMmItYzkwMDY4OTkifSwidHlwZSI6IkNsdXN0ZXJJUCJ9LCJzdGF0dXMiOnsibG9hZEJhbGFuY2VyIjp7fX19"}]'::jsonb, 
    '{"job_id": "019a6b67-4733-7194-8591-ec405bb4bcd9", "priority": "low", "queue_id": "5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1", "quota_items": [{"replica": 1, "priority": "low", "cpu_cores": 1, "host_mem_mib": 8192, "machine_model": "V100-1", "accelerator_count": 0}], "storage_quota_usages": null}'::jsonb
) ON CONFLICT (id) DO NOTHING;
INSERT INTO job_pods (id, name, job_id, workload_type, workload_id, created_at, updated_at, deleted_at, state, state_reason, containers) 
VALUES (
    '019a6b65-4da3-7c55-aef3-c24b9f3bf0f2', 
    'serving-20251110013521-019a6b67-3750-7cda-b233-0734c900689msds2', 
    '019a6b67-4733-7194-8591-ec405bb4bcd9', 
    'INFER', 
    '019a6b67-3750-7cda-b233-0734c9006899', 
    '2025-11-10 01:33:12.484454+00', 
    '2025-11-10 01:33:12.484454+00', 
    NULL, 
    'POD_PENDING', 
    '',
    '[{"ID": "containerd://968030b99bc69f4c2dd5ef215c4273f0c1acbb394bcc3a9ef398b76098e8ea76", "Name": "agent"}]'
) ON CONFLICT (id) DO NOTHING;

-- 任务4(SUCCEEDED, TRAINING)
INSERT INTO jobs (id, name, owner_id, queue_id, queue_name, project_id, organization_id, cluster_id, workload_type, 
workload_id, priority, created_at, updated_at, deleted_at, state, state_reason, state_message, 
ready_replicas, replica_status, started_at, finished_at, latest_op_id, k8s_objects, job_quota_request_detail)
VALUES (
    '019b3a3d-4355-7ad4-9f8e-dd29c848d75f', 
    'job4',
    5, 
    '4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0', 
    'queue112',
    'b2c3d4e5-f6a7-4891-bcde-f23456789012', 
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 
    '00000000-0000-0000-0000-000000000000', 
    'TRAINING', 
    '019b3a3d-4355-7ad4-9f8e-dd29c848d75f', 
    'high', 
    '2025-11-07 09:37:36.901958+00', 
    '2025-11-07 09:43:09.181476+00', 
    NULL, 
    'SUCCEEDED', 
    '', 
    '', 
    0,
    '{}', 
    '2025-11-07 09:37:37.504545+00', 
    '2025-11-07 09:43:09.180999+00', 
    '019b39ac-d69a-7d9e-8fb4-a25a30e713fb', 
    '[{"Type": "PYTORCH_JOB", "IsCrucial": true, "K8sObjectBytes": "eyJraW5kIjoiUHlUb3JjaEpvYiIsImFwaVZlcnNpb24iOiJrdWJlZmxvdy5vcmcvdjEiLCJtZXRhZGF0YSI6eyJuYW1lIjoidHJhaW4tMDE5YTVkYWQtOTZiMi03NjczLTk2OTItMDc5ZjI5YmI5Y2EyIiwibmFtZXNwYWNlIjoiZGV2IiwibGFiZWxzIjp7ImFpcGlsb3Qtcm9sZSI6InRyYWluLXdvcmtsb2FkIiwiYWlwaWxvdC5ianVjaS5pby9pZCI6IjAxOWE1ZGFkLTk2YjItNzY3My05NjkyLTA3OWYyOWJiOWNhMiIsImFpcGlsb3QuYmp1Y2kuaW8vcHJvamVjdCI6ImIyYzNkNGU1LWY2YTctNDg5MS1iY2RlLWYyMzQ1Njc4OTAxMiIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS1uYW1lIjoiIiwiYWlwaWxvdC5ianVjaS5pby9ydW50aW1lLXR5cGUiOiJUUkFJTklORyIsImFpcGlsb3QuYmp1Y2kuaW8vdHJhaW4tZnJhbWV3b3JrIjoiUHlUb3JjaEpvYiIsImFpcGlsb3QuYmp1Y2kuaW8vdXNlciI6IjUifX0sInNwZWMiOnsicnVuUG9saWN5Ijp7InNjaGVkdWxpbmdQb2xpY3kiOnsicXVldWUiOiJjM2Q0ZTVmNi1hN2I4LTQ5MDEtY2RlZi0zNDU2Nzg5MDEyMzQifX0sInB5dG9yY2hSZXBsaWNhU3BlY3MiOnsiTWFzdGVyIjpudWxsLCJXb3JrZXIiOnsicmVwbGljYXMiOjEsInRlbXBsYXRlIjp7Im1ldGFkYXRhIjp7ImxhYmVscyI6eyJhaXBpbG90LXJvbGUiOiJ0cmFpbi13b3JrbG9hZCIsImFpcGlsb3QuYmp1Y2kuaW8vaWQiOiIwMTlhNWRhZC05NmIyLTc2NzMtOTY5Mi0wNzlmMjliYjljYTIiLCJhaXBpbG90LmJqdWNpLmlvL3Byb2plY3QiOiJiMmMzZDRlNS1mNmE3LTQ4OTEtYmNkZS1mMjM0NTY3ODkwMTIiLCJhaXBpbG90LmJqdWNpLmlvL3J1bnRpbWUtbmFtZSI6IiIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS10eXBlIjoiVFJBSU5JTkciLCJhaXBpbG90LmJqdWNpLmlvL3RyYWluLWZyYW1ld29yayI6IlB5VG9yY2hKb2IiLCJhaXBpbG90LmJqdWNpLmlvL3VzZXIiOiI1In19LCJzcGVjIjp7InZvbHVtZXMiOlt7Im5hbWUiOiJhaXBpbG90LXRvb2xzIiwiZW1wdHlEaXIiOnt9fSx7Im5hbWUiOiJ0bXAtdm9sdW1lIiwiZW1wdHlEaXIiOnt9fSx7Im5hbWUiOiJkc2htIiwiZW1wdHlEaXIiOnsibWVkaXVtIjoiTWVtb3J5In19XSwiaW5pdENvbnRhaW5lcnMiOlt7Im5hbWUiOiJpbnN0YWxsIiwiaW1hZ2UiOiJodWIuYmp1Y2kuaW8vYWktcGxhdGZvcm0vYWlwaWxvdC13b3JrZXI6Mi4wLjAtYW1kNjQiLCJjb21tYW5kIjpbInNoIiwiLWMiLCJjZCAke0RMX1RPUF9ESVI6LS9vcHQvdWNpL2FpLXBsYXRmb3JtfTsgY3AgLXJmIGxhdW5jaGVyIHNpdGUtcGFja2FnZXMgL2FpcGlsb3QtdG9vbHMvIl0sInJlc291cmNlcyI6e30sInZvbHVtZU1vdW50cyI6W3sibmFtZSI6ImFpcGlsb3QtdG9vbHMiLCJtb3VudFBhdGgiOiIvYWlwaWxvdC10b29scy8ifV0sImltYWdlUHVsbFBvbGljeSI6IkFsd2F5cyJ9XSwiY29udGFpbmVycyI6W3sibmFtZSI6InB5dG9yY2giLCJpbWFnZSI6Imh1Yi5ianVjaS5pby9haS1wbGF0Zm9ybS9haXBpbG90LXJ1bnRpbWUtdmxsbS1jcHUtcnQyNS4xLXB5My4xMjoxLjYuMC1hbWQ2NCIsImNvbW1hbmQiOlsic2xlZXAgMjQwIl0sImVudiI6W3sibmFtZSI6IkRMX1VTRVJfQ01EIiwidmFsdWUiOiJzbGVlcCAyNDAifSx7Im5hbWUiOiJETF9UUkFJTl9DT0RFIiwidmFsdWUiOiJCVUlMVElOLVRSQUlOSU5HIn0seyJuYW1lIjoiRExfSk9CX1BBUkFNUyIsInZhbHVlIjoiZXlKa1lYUmhjMlYwY3lJNmUzMHNJbkJ5WlhSeVlXbHVYMjF2WkdWc0lqcDdmWDA9In0seyJuYW1lIjoiRExfSk9CX1JPTEUiLCJ2YWx1ZSI6IldvcmtlciJ9LHsibmFtZSI6IkRMX01FVFJJQ1NfU1ZDX1VSTCIsInZhbHVlIjoiL2FwaS92Mi9tZXRyaWNzIn0seyJuYW1lIjoiRExfU0lfTU5UUEFUSCIsInZhbHVlIjoiL2V0Yy9haXBpbG90L3RyYWluLXNlY3VyaXR5In0seyJuYW1lIjoiRExfV09SS19ESVIiLCJ2YWx1ZSI6Ii93b3Jrc3BhY2UvdGVzdHVzZXItMy8wMTlhNWRhZC05NmIyLTc2NzMtOTY5Mi0wNzlmMjliYjljYTIvIn1dLCJyZXNvdXJjZXMiOnsibGltaXRzIjp7ImNwdSI6IjE0MDBtIiwibWVtb3J5IjoiMUdpIn0sInJlcXVlc3RzIjp7ImNwdSI6IjE0MDBtIiwibWVtb3J5IjoiMUdpIn19LCJ2b2x1bWVNb3VudHMiOlt7Im5hbWUiOiJkc2htIiwibW91bnRQYXRoIjoiL2Rldi9zaG0ifSx7Im5hbWUiOiJhaXBpbG90LXRvb2xzIiwibW91bnRQYXRoIjoiL29wdC91Y2kvYWktcGxhdGZvcm0ifSx7Im5hbWUiOiJ0bXAtdm9sdW1lIiwibW91bnRQYXRoIjoiL3RtcCJ9XX1dLCJzZXJ2aWNlQWNjb3VudE5hbWUiOiJkZWZhdWx0IiwiYXV0b21vdW50U2VydmljZUFjY291bnRUb2tlbiI6ZmFsc2UsInNjaGVkdWxlck5hbWUiOiJ2b2xjYW5vIn19LCJyZXN0YXJ0UG9saWN5IjoiT25GYWlsdXJlIn19fSwic3RhdHVzIjp7fX0="}]'::jsonb,
    '{"job_id": "019a5dad-96b2-7673-9692-079f29bb9ca2", "priority": "high", "queue_id": "4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0", "quota_items": [{"replica": 1, "priority": "high", "cpu_cores": 1, "host_mem_mib": 1024, "machine_model": "V100-1", "accelerator_count": 1}, {"replica": 0, "priority": "high", "cpu_cores": 30, "host_mem_mib": 8192, "machine_model": "V100-1", "accelerator_count": 1}], "storage_quota_usages": null}'::jsonb
) ON CONFLICT (id) DO NOTHING;
INSERT INTO job_operations (id, job_id, created_at, updated_at, deleted_at, phase, phase_reason,
 phase_message, executed, scheduled, scheduled_at, executed_at, description, type, k8s_objects, 
 job_quota_request_detail) 
 VALUES (
    '019b39ab-f8f3-7d98-932d-3d34dffb5725', 
    '019b3a3d-4355-7ad4-9f8e-dd29c848d75f', 
    '2025-11-07 09:37:36.897931+00', 
    '2025-11-07 09:38:24.273088+00', 
    NULL, 
    'OP_SUCCEEDED', 
    '', 
    '', 
    true,
    true, 
    '2025-11-07 09:37:37.504545+00', 
    '2025-11-07 09:37:37.536754+00', 
    '', 
    'START', 
    '[{"Type": "PYTORCH_JOB", "IsCrucial": true, "K8sObjectBytes": "eyJraW5kIjoiUHlUb3JjaEpvYiIsImFwaVZlcnNpb24iOiJrdWJlZmxvdy5vcmcvdjEiLCJtZXRhZGF0YSI6eyJuYW1lIjoidHJhaW4tMDE5YTVkYWQtOTZiMi03NjczLTk2OTItMDc5ZjI5YmI5Y2EyIiwibmFtZXNwYWNlIjoiZGV2IiwibGFiZWxzIjp7ImFpcGlsb3Qtcm9sZSI6InRyYWluLXdvcmtsb2FkIiwiYWlwaWxvdC5ianVjaS5pby9pZCI6IjAxOWE1ZGFkLTk2YjItNzY3My05NjkyLTA3OWYyOWJiOWNhMiIsImFpcGlsb3QuYmp1Y2kuaW8vcHJvamVjdCI6ImIyYzNkNGU1LWY2YTctNDg5MS1iY2RlLWYyMzQ1Njc4OTAxMiIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS1uYW1lIjoiIiwiYWlwaWxvdC5ianVjaS5pby9ydW50aW1lLXR5cGUiOiJUUkFJTklORyIsImFpcGlsb3QuYmp1Y2kuaW8vdHJhaW4tZnJhbWV3b3JrIjoiUHlUb3JjaEpvYiIsImFpcGlsb3QuYmp1Y2kuaW8vdXNlciI6IjUifX0sInNwZWMiOnsicnVuUG9saWN5Ijp7InNjaGVkdWxpbmdQb2xpY3kiOnsicXVldWUiOiJjM2Q0ZTVmNi1hN2I4LTQ5MDEtY2RlZi0zNDU2Nzg5MDEyMzQifX0sInB5dG9yY2hSZXBsaWNhU3BlY3MiOnsiTWFzdGVyIjpudWxsLCJXb3JrZXIiOnsicmVwbGljYXMiOjEsInRlbXBsYXRlIjp7Im1ldGFkYXRhIjp7ImxhYmVscyI6eyJhaXBpbG90LXJvbGUiOiJ0cmFpbi13b3JrbG9hZCIsImFpcGlsb3QuYmp1Y2kuaW8vaWQiOiIwMTlhNWRhZC05NmIyLTc2NzMtOTY5Mi0wNzlmMjliYjljYTIiLCJhaXBpbG90LmJqdWNpLmlvL3Byb2plY3QiOiJiMmMzZDRlNS1mNmE3LTQ4OTEtYmNkZS1mMjM0NTY3ODkwMTIiLCJhaXBpbG90LmJqdWNpLmlvL3J1bnRpbWUtbmFtZSI6IiIsImFpcGlsb3QuYmp1Y2kuaW8vcnVudGltZS10eXBlIjoiVFJBSU5JTkciLCJhaXBpbG90LmJqdWNpLmlvL3RyYWluLWZyYW1ld29yayI6IlB5VG9yY2hKb2IiLCJhaXBpbG90LmJqdWNpLmlvL3VzZXIiOiI1In19LCJzcGVjIjp7InZvbHVtZXMiOlt7Im5hbWUiOiJhaXBpbG90LXRvb2xzIiwiZW1wdHlEaXIiOnt9fSx7Im5hbWUiOiJ0bXAtdm9sdW1lIiwiZW1wdHlEaXIiOnt9fSx7Im5hbWUiOiJkc2htIiwiZW1wdHlEaXIiOnsibWVkaXVtIjoiTWVtb3J5In19XSwiaW5pdENvbnRhaW5lcnMiOlt7Im5hbWUiOiJpbnN0YWxsIiwiaW1hZ2UiOiJodWIuYmp1Y2kuaW8vYWktcGxhdGZvcm0vYWlwaWxvdC13b3JrZXI6Mi4wLjAtYW1kNjQiLCJjb21tYW5kIjpbInNoIiwiLWMiLCJjZCAke0RMX1RPUF9ESVI6LS9vcHQvdWNpL2FpLXBsYXRmb3JtfTsgY3AgLXJmIGxhdW5jaGVyIHNpdGUtcGFja2FnZXMgL2FpcGlsb3QtdG9vbHMvIl0sInJlc291cmNlcyI6e30sInZvbHVtZU1vdW50cyI6W3sibmFtZSI6ImFpcGlsb3QtdG9vbHMiLCJtb3VudFBhdGgiOiIvYWlwaWxvdC10b29scy8ifV0sImltYWdlUHVsbFBvbGljeSI6IkFsd2F5cyJ9XSwiY29udGFpbmVycyI6W3sibmFtZSI6InB5dG9yY2giLCJpbWFnZSI6Imh1Yi5ianVjaS5pby9haS1wbGF0Zm9ybS9haXBpbG90LXJ1bnRpbWUtdmxsbS1jcHUtcnQyNS4xLXB5My4xMjoxLjYuMC1hbWQ2NCIsImNvbW1hbmQiOlsic2xlZXAgMjQwIl0sImVudiI6W3sibmFtZSI6IkRMX1VTRVJfQ01EIiwidmFsdWUiOiJzbGVlcCAyNDAifSx7Im5hbWUiOiJETF9UUkFJTl9DT0RFIiwidmFsdWUiOiJCVUlMVElOLVRSQUlOSU5HIn0seyJuYW1lIjoiRExfSk9CX1BBUkFNUyIsInZhbHVlIjoiZXlKa1lYUmhjMlYwY3lJNmUzMHNJbkJ5WlhSeVlXbHVYMjF2WkdWc0lqcDdmWDA9In0seyJuYW1lIjoiRExfSk9CX1JPTEUiLCJ2YWx1ZSI6IldvcmtlciJ9LHsibmFtZSI6IkRMX01FVFJJQ1NfU1ZDX1VSTCIsInZhbHVlIjoiL2FwaS92Mi9tZXRyaWNzIn0seyJuYW1lIjoiRExfU0lfTU5UUEFUSCIsInZhbHVlIjoiL2V0Yy9haXBpbG90L3RyYWluLXNlY3VyaXR5In0seyJuYW1lIjoiRExfV09SS19ESVIiLCJ2YWx1ZSI6Ii93b3Jrc3BhY2UvdGVzdHVzZXItMy8wMTlhNWRhZC05NmIyLTc2NzMtOTY5Mi0wNzlmMjliYjljYTIvIn1dLCJyZXNvdXJjZXMiOnsibGltaXRzIjp7ImNwdSI6IjE0MDBtIiwibWVtb3J5IjoiMUdpIn0sInJlcXVlc3RzIjp7ImNwdSI6IjE0MDBtIiwibWVtb3J5IjoiMUdpIn19LCJ2b2x1bWVNb3VudHMiOlt7Im5hbWUiOiJkc2htIiwibW91bnRQYXRoIjoiL2Rldi9zaG0ifSx7Im5hbWUiOiJhaXBpbG90LXRvb2xzIiwibW91bnRQYXRoIjoiL29wdC91Y2kvYWktcGxhdGZvcm0ifSx7Im5hbWUiOiJ0bXAtdm9sdW1lIiwibW91bnRQYXRoIjoiL3RtcCJ9XX1dLCJzZXJ2aWNlQWNjb3VudE5hbWUiOiJkZWZhdWx0IiwiYXV0b21vdW50U2VydmljZUFjY291bnRUb2tlbiI6ZmFsc2UsInNjaGVkdWxlck5hbWUiOiJ2b2xjYW5vIn19LCJyZXN0YXJ0UG9saWN5IjoiT25GYWlsdXJlIn19fSwic3RhdHVzIjp7fX0="}]'::jsonb, 
    '{"job_id": "019a5dad-96b2-7673-9692-079f29bb9ca2", "priority": "high", "queue_id": "4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0", "quota_items": [{"replica": 1, "priority": "high", "cpu_cores": 1, "host_mem_mib": 1024, "machine_model": "V100-1", "accelerator_count": 1}, {"replica": 0, "priority": "high", "cpu_cores": 30, "host_mem_mib": 8192, "machine_model": "V100-1", "accelerator_count": 1}], "storage_quota_usages": null}'::jsonb
 ) ON CONFLICT (id) DO NOTHING;
INSERT INTO job_operations (id, job_id, created_at, updated_at, deleted_at, phase, phase_reason,
 phase_message, executed, scheduled, scheduled_at, executed_at, description, type, k8s_objects, 
 job_quota_request_detail) 
VALUES (
    '019b39ac-d69a-7d9e-8fb4-a25a30e713fb', 
    '019b3a3d-4355-7ad4-9f8e-dd29c848d75f', 
    '2025-11-07 09:43:09.153074+00', 
    '2025-11-07 09:43:09.183936+00', 
    NULL, 
    'OP_SUCCEEDED', 
    '', 
    '', 
    true, 
    true, 
    '2025-11-07 09:43:09.180999+00', 
    '2025-11-07 09:43:09.170379+00', 
    '', 
    'SUCCEED', 
    NULL, 
    '{"job_id": "", "priority": "", "queue_id": "", "quota_items": null, "storage_quota_usages": null}'::jsonb
) ON CONFLICT (id) DO NOTHING;
INSERT INTO job_resource_relations (id, job_id, resource_id, version_id, resource_type, model_type, owner_type, created_at, updated_at, deleted_at)
VALUES (
    '019b39ab-f915-7722-b8eb-7ddbe554e02c',
    '019b3a3d-4355-7ad4-9f8e-dd29c848d75f',
    'd4e5f6a7-b8c9-4012-d3e4-f5a6b7c8d9e1',
    'c6d7e8f9-a0b1-2345-6789-012345678914',
    'DATASET',
    NULL,
    NULL,
    '2025-11-07 08:57:01.714977+00', 
    '2025-11-07 09:00:53.841868+00',
    NULL
) ON CONFLICT (id) DO NOTHING;