const awsBucketResource = new aws.s3.Bucket("awsBucketResource", {
    accelerationStatus: "string",
    acl: "string",
    arn: "string",
    bucket: "string",
    bucketPrefix: "string",
    corsRules: [{
        allowedMethods: ["string"],
        allowedOrigins: ["string"],
        allowedHeaders: ["string"],
        exposeHeaders: ["string"],
        maxAgeSeconds: 0,
    }],
    forceDestroy: false,
    grants: [{
        permissions: ["string"],
        type: "string",
        id: "string",
        uri: "string",
    }],
    hostedZoneId: "string",
    lifecycleRules: [{
        enabled: false,
        abortIncompleteMultipartUploadDays: 0,
        expiration: {
            date: "string",
            days: 0,
            expiredObjectDeleteMarker: false,
        },
        id: "string",
        noncurrentVersionExpiration: {
            days: 0,
        },
        noncurrentVersionTransitions: [{
            storageClass: "string",
            days: 0,
        }],
        prefix: "string",
        tags: {
            string: "string",
        },
        transitions: [{
            storageClass: "string",
            date: "string",
            days: 0,
        }],
    }],
    loggings: [{
        targetBucket: "string",
        targetPrefix: "string",
    }],
    objectLockConfiguration: {
        objectLockEnabled: "string",
        rule: {
            defaultRetention: {
                mode: "string",
                days: 0,
                years: 0,
            },
        },
    },
    policy: "string",
    replicationConfiguration: {
        role: "string",
        rules: [{
            destination: {
                bucket: "string",
                accessControlTranslation: {
                    owner: "string",
                },
                accountId: "string",
                metrics: {
                    minutes: 0,
                    status: "string",
                },
                replicaKmsKeyId: "string",
                replicationTime: {
                    minutes: 0,
                    status: "string",
                },
                storageClass: "string",
            },
            status: "string",
            deleteMarkerReplicationStatus: "string",
            filter: {
                prefix: "string",
                tags: {
                    string: "string",
                },
            },
            id: "string",
            prefix: "string",
            priority: 0,
            sourceSelectionCriteria: {
                sseKmsEncryptedObjects: {
                    enabled: false,
                },
            },
        }],
    },
    requestPayer: "string",
    serverSideEncryptionConfiguration: {
        rule: {
            applyServerSideEncryptionByDefault: {
                sseAlgorithm: "string",
                kmsMasterKeyId: "string",
            },
            bucketKeyEnabled: false,
        },
    },
    tags: {
        string: "string",
    },
    versioning: {
        enabled: false,
        mfaDelete: false,
    },
    website: {
        errorDocument: "string",
        indexDocument: "string",
        redirectAllRequestsTo: "string",
        routingRules: "string",
    },
    websiteDomain: "string",
    websiteEndpoint: "string",
});