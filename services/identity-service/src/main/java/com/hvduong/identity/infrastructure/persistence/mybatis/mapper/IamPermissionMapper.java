package com.hvduong.identity.infrastructure.persistence.mybatis.mapper;

import com.hvduong.identity.domain.entity.*;

import java.util.List;

import org.apache.ibatis.annotations.Param;

public interface IamPermissionMapper {
    void insert(IamPermissionRow row);
    
    IamPermissionRow findByCode(@Param("permissionCode") String permissionCode);

    List<String> findAllCodes();
}
