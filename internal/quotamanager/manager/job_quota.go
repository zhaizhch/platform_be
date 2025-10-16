package manager

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	cache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/computing_quota_cache"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"
)

// PreCheckJobQuota check if job requested resource is validated
func (m *InternalQuotaManager) PreCheckJobQuota(ctx context.Context, req *pb.PreCheckQuotaRequest) error {
	logger := trace.GetLogger(ctx)
	quotaID, err := m.computingQuotaCache.GetQuotaIDByEntityID(req.JobQuotaDetail.QueueId)
	if err != nil {
		logger.Errorf("PutJobQuota GetQuotaIDByEntityID failed, err: %v", err)
		return errors.NewRPCError(codes.QueryQuotaErr,
			fmt.Sprintf("PutJobQuota GetQuotaIDByEntityID failed: %v", err))
	}
	consumer := cache.PbJobRequestToConsumerInfo(req.JobQuotaDetail, types.MustParseUUID(quotaID))
	_, err = m.computingQuotaCache.PreCheck(consumer)
	return err
}

// PutJobQuota check if quota is enough and put the job quota into cache
/**
PutJobQuota 用于检查并扣除批量Job的配额资源
该接口会先验证当前配额是否满足请求量，若不足则返回错误（保证原子性：要么全量扣除，要么不扣除）；
若配额充足，则从内存中原子性地扣除对应配额量，并返回nil错误。
如果storageQuota不为空，则同时扣除存储配额。
如果存储配额不满足要求，则回滚计算配额的扣减。

返回值:
  error - 配额不足或预检测失败法时返回具体错误，成功时返回nil

错误类型:
  - Result_SUCCESS: 当剩余配额大于请求配额时返回
  - Result_PRECHECK_FAILED: 配额预检测失败时返回
  - Result_FAILED: 当剩余配额小于请求配额时返回
*/
func (m *InternalQuotaManager) PutJobQuota(ctx context.Context,
	request *pb.JobQuotaRequest,
) (reply *pb.JobQuotaResponse, err error) {
	logger := trace.GetLogger(ctx)
	reply = &pb.JobQuotaResponse{
		Items: make([]*pb.JobQuotaResponseDetail, 0, len(request.JobQuotaDetailList)),
	}
	for _, job := range request.JobQuotaDetailList {
		quotaID, err := m.computingQuotaCache.GetQuotaIDByEntityID(job.QueueId)
		if err != nil {
			logger.Errorf("PutJobQuota GetQuotaIDByEntityID failed, err: %v", err)
			reply.Items = append(reply.Items, &pb.JobQuotaResponseDetail{
				JobId:   job.JobId,
				QueueId: job.QueueId,
				Result:  pb.Result_FAILED,
				Message: fmt.Sprintf("PutJobQuota GetQuotaIDByEntityID failed: %v", err),
			})
			continue
		}
		// get active consumer before put job quota, used for rollback
		activeConsumer, _ := m.computingQuotaCache.GetActiveConsumers(types.MustParseUUID(quotaID),
			types.MustParseUUID(job.JobId))
		var quotaItems []*pbcommon.ComputingQuotaItem
		if activeConsumer != nil {
			quotaItems = activeConsumer.RawRequestResources.QuotaItems
		}

		err = m.computingQuotaCache.PutJobQuota(job)
		result := pb.Result_SUCCESS
		var message string
		if err != nil {
			logger.Errorf("put job(%v) quota failed, err: %v", job.JobId, err)
			message = err.Error()
			if errors.IsError(err, codes.QuotaPreCheckFailed) {
				result = pb.Result_PRECHECK_FAILED
			} else {
				result = pb.Result_FAILED
			}
		}
		if job.StorageQuotaUsages != nil {
			err = m.storageQuotaCache.PutUsedStorageQuota(job.StorageQuotaUsages)
			if err != nil {
				// rollback computing quota
				// 因为是内存操作，而且是回滚操作，不会配额检测不通过，这里不会报错
				_ = m.computingQuotaCache.PutJobQuota(&pbcommon.JobQuotaRequestDetail{
					QuotaItems: quotaItems,
					JobId:      job.JobId,
					QueueId:    job.QueueId,
					Priority:   job.Priority,
				})
				result = pb.Result_FAILED
				message = err.Error()
			}
		}
		reply.Items = append(reply.Items, &pb.JobQuotaResponseDetail{
			JobId:   job.JobId,
			QueueId: job.QueueId,
			Result:  result,
			Message: message,
		})
	}
	return reply, nil
}
